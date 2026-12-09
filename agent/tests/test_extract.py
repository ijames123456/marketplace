"""The call to the model, the command line, and what the installed SDK accepts."""

import inspect
import logging
from types import SimpleNamespace

import anthropic
import pytest
from fakes import FakeMessages, draft_json, response

from marketplace_agent.cli import main
from marketplace_agent.config import Settings
from marketplace_agent.extract import (
    ExtractionError,
    InvalidOutputError,
    RefusedError,
    TruncatedError,
    build_request,
    extract_plan,
)

SETTINGS = Settings(model="claude-opus-5-5", effort="medium", use_fallbacks=True)
CANARY = "canary-secret-text"


def test_request_shape() -> None:
    """User text goes in the user role; rejected parameters are absent."""
    messages = FakeMessages(response(draft_json()))
    plan = extract_plan(messages, SETTINGS, "  หาหูฟังไม่เกิน 2,000 บาท ")
    request = messages.requests[0]
    assert plan is not None and plan.max_price_satang == 200000
    assert request["messages"] == [{"role": "user", "content": "หาหูฟังไม่เกิน 2,000 บาท"}]
    assert request["output_config"]["effort"] == "medium"
    assert request["output_config"]["format"]["type"] == "json_schema"
    assert request["fallbacks"] == "default"
    assert not {"thinking", "temperature", "top_p", "tool_choice"} & request.keys()


def test_fallbacks_can_be_off() -> None:
    """No beta header without fallbacks."""
    request = build_request(Settings("claude-haiku-5-5", "low", False), "x")
    assert not {"betas", "fallbacks"} & request.keys()


@pytest.mark.parametrize(
    ("stop_reason", "error"),
    [("refusal", RefusedError), ("max_tokens", TruncatedError), ("pause_turn", ExtractionError)],
)
def test_unfinished_answers(stop_reason: str, error: type[Exception]) -> None:
    """The stop reason is checked before the content.

    Args:
        stop_reason: the reply's stop reason.
        error: the expected exception.
    """
    with pytest.raises(error):
        extract_plan(FakeMessages(response(draft_json(), stop_reason)), SETTINGS, "x")


@pytest.mark.parametrize(
    "answer",
    [
        f"not json {CANARY}",
        draft_json(extra=CANARY),
        draft_json(in_stock_only="true"),
        draft_json(max_price=CANARY),
    ],
)
def test_bad_answers_do_not_leak(answer: str, caplog: pytest.LogCaptureFixture) -> None:
    """Errors and logs hold neither the user text nor the model's answer.

    Args:
        answer: the model's reply.
        caplog: captured log records.
    """
    caplog.set_level(logging.DEBUG)
    with pytest.raises(InvalidOutputError) as caught:
        extract_plan(FakeMessages(response(answer)), SETTINGS, CANARY)
    assert CANARY not in str(caught.value)
    assert caught.value.__suppress_context__
    assert CANARY not in caplog.text
    assert "input_tokens=300" in caplog.text


@pytest.mark.parametrize("text", ["   ", "x" * 501])
def test_bad_input_is_not_sent(text: str) -> None:
    """No billed call for blank or huge input.

    Args:
        text: the user text.
    """
    messages = FakeMessages(response(draft_json()))
    with pytest.raises(ValueError):
        extract_plan(messages, SETTINGS, text)
    assert messages.requests == []


@pytest.mark.parametrize(
    ("reply", "code"),
    [
        (response(draft_json()), 0),
        (response("", "refusal"), 1),
        (response(draft_json(is_product_search=False)), 2),
    ],
)
def test_cli_exit_codes(reply: SimpleNamespace, code: int) -> None:
    """Each outcome has its own exit code.

    Args:
        reply: the model's response.
        code: the expected exit code.
    """
    client = SimpleNamespace(beta=SimpleNamespace(messages=FakeMessages(reply)))
    assert main(["หาหูฟัง"], make_client=lambda: client) == code


def test_cli_without_credentials(capsys: pytest.CaptureFixture[str]) -> None:
    """The real SDK finds no key and the command says so without a traceback.

    Args:
        capsys: captured output.
    """
    client = anthropic.Anthropic(base_url="http://127.0.0.1:9", max_retries=0)
    # Cleared on the client: a login profile on disk would otherwise be picked up.
    client.api_key = client.auth_token = client.credentials = None
    assert main(["x"], make_client=lambda: client) == 1
    assert "credentials" in capsys.readouterr().err


def test_installed_sdk_accepts_the_request() -> None:
    """Catch a renamed parameter without calling the API."""
    client = anthropic.Anthropic(api_key="not-a-real-key")
    parameters = inspect.signature(client.beta.messages.create).parameters
    assert set(build_request(SETTINGS, "x")) <= set(parameters)
    counting = inspect.signature(client.messages.count_tokens).parameters
    assert {"model", "system", "messages"} <= set(counting)
