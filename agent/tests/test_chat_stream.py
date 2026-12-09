"""Streaming through the tool loop, and the event format. No key, no network."""

import logging
from types import SimpleNamespace

import anthropic
import httpx2
import pytest
from fakes import P1_PAGE, FakeMessages, catalog, response, search_call, tool_turn

from marketplace_agent.assistant import answer
from marketplace_agent.chat_events import (
    PING,
    RESET,
    ClientGone,
    Event,
    encode,
    error_code,
    tool_event,
)
from marketplace_agent.config import Settings
from marketplace_agent.extract import (
    ExtractionError,
    InvalidOutputError,
    LoopLimitError,
    RefusedError,
    TruncatedError,
)
from marketplace_agent.openai_compat import LLMError
from marketplace_agent.providers import anthropic_client

SETTINGS = Settings(model="claude-opus-5-5", effort="medium", use_fallbacks=True)


def ok_catalog() -> tuple[httpx2.Client, list[httpx2.Request]]:
    """Build a catalog with one product.

    Returns:
        The client and its requests.
    """
    return catalog(lambda request: httpx2.Response(200, json=P1_PAGE))


def run(messages: FakeMessages, http: httpx2.Client) -> tuple[str, list[Event]]:
    """Answer and collect the events, without the keepalives.

    Args:
        messages: the scripted model.
        http: the catalog.

    Returns:
        The final text and the events.
    """
    events: list[Event] = []
    reply = answer(messages, http, SETTINGS, "x", events.append)
    return reply, [event for event in events if event != PING]


def test_text_arrives_in_pieces() -> None:
    """The pieces add up to the returned answer."""
    reply, events = run(FakeMessages(response("เจอหูฟังหนึ่งรายการ")), ok_catalog()[0])
    assert len(events) > 1
    assert "".join(event["text"] for event in events) == reply == "เจอหูฟังหนึ่งรายการ"


@pytest.mark.parametrize(("status", "ok"), [(200, True), (500, False)])
def test_tool_outcome_is_reported(status: int, ok: bool) -> None:
    """A failed tool is an event, and the answer still arrives.

    Args:
        status: what the catalog answers.
        ok: the expected outcome.
    """
    http, _ = catalog(lambda request: httpx2.Response(status, json=P1_PAGE))
    messages = FakeMessages(tool_turn(search_call("a", "x")), response("ok"))
    reply, events = run(messages, http)
    assert events[0] == {"type": "tool", "name": "search_products", "ok": ok}
    assert reply == "ok"


def test_made_up_tool_name_is_not_passed_on() -> None:
    """The browser only sees names this program knows."""
    assert tool_event("<script>", False)["name"] == "unknown"


def test_fallback_resets_the_answer() -> None:
    """Text of the model that gave up is neither kept nor returned."""
    turn = response("new")
    turn.content = [
        SimpleNamespace(type="text", text="old"),
        SimpleNamespace(type="fallback"),
        *turn.content,
    ]
    reply, events = run(FakeMessages(turn), ok_catalog()[0])
    assert reply == "new"
    assert events == [{"type": "text", "text": "old"}, RESET, {"type": "text", "text": "new"}]


def test_reset_after_a_tool_round() -> None:
    """Text written before a tool call is dropped from the page, like from the answer."""
    messages = FakeMessages(tool_turn(search_call("a", "x")), response("final"))
    reply, events = run(messages, ok_catalog()[0])
    assert reply == "final"
    kinds = [event["type"] for event in events]
    assert kinds[:2] == ["tool", "reset"]
    assert set(kinds[2:]) == {"text"}
    assert "".join(event["text"] for event in events[2:]) == "final"


def gone(event: Event) -> None:
    """Fail like a closed browser.

    Args:
        event: ignored.

    Raises:
        ClientGone: always.
    """
    raise ClientGone


def test_client_gone_stops_everything() -> None:
    """The upstream stream is closed, and no tool or further call runs."""
    messages = FakeMessages(tool_turn(search_call("a", "x")), response("never"))
    http, seen = ok_catalog()
    with pytest.raises(ClientGone):
        answer(messages, http, SETTINGS, "x", gone)
    assert messages.streams[0].closed
    assert len(messages.requests) == 1
    assert seen == []


@pytest.mark.parametrize(
    ("error", "code"),
    [
        (RefusedError(), "refused"),
        (TruncatedError(), "truncated"),
        (LoopLimitError(), "loop_limit"),
        (InvalidOutputError(), "bad_answer"),
        (ExtractionError(), "bad_answer"),
        # LLMError extends ExtractionError; a failed call is not a bad answer.
        (LLMError("x", 429), "model_error"),
        (anthropic.AnthropicError(), "model_error"),
        (httpx2.ReadTimeout("x"), "model_error"),
        (httpx2.RemoteProtocolError("x"), "model_error"),
        (TypeError("Could not resolve authentication method"), "not_configured"),
        (TypeError("x"), "internal"),
        (AttributeError("x"), "internal"),
    ],
)
def test_error_codes(error: Exception, code: str) -> None:
    """Each failure has a fixed code.

    Args:
        error: what was raised.
        code: what the browser is told.
    """
    assert error_code(error) == code


def test_a_frame_is_one_line() -> None:
    """Newlines in the text cannot end a frame, and Thai stays UTF-8."""
    frame = encode({"type": "text", "text": "ก\n\ndata: x"})
    assert frame.count(b"\n") == 2 and frame.endswith(b"\n\n")
    assert "ก".encode() in frame
    assert encode(PING) == b": ping\n\n"


def test_nothing_secret_is_logged(caplog: pytest.LogCaptureFixture) -> None:
    """Streaming adds no log line with the answer.

    Args:
        caplog: captured log records.
    """
    caplog.set_level(logging.DEBUG)
    run(FakeMessages(response("canary-answer")), ok_catalog()[0])
    assert "canary" not in caplog.text


def test_real_client_settings(monkeypatch: pytest.MonkeyPatch) -> None:
    """Retries and timeouts are chosen, not inherited by accident.

    Args:
        monkeypatch: environment patcher.
    """
    monkeypatch.setenv("ANTHROPIC_API_KEY", "not-a-real-key")
    client = anthropic_client()
    assert client.max_retries == 0
    assert (client.timeout.read, client.timeout.connect) == (60.0, 5.0)
