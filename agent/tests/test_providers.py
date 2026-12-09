"""The free providers: request and reply translation, and choosing a client."""

import json
from types import SimpleNamespace
from typing import Any

import httpx2
import pytest
from fakes import P1_PAGE, catalog, draft_json

from marketplace_agent.assistant import answer
from marketplace_agent.config import Settings, load_settings
from marketplace_agent.extract import (
    ExtractionError,
    InvalidOutputError,
    extract_plan,
)
from marketplace_agent.openai_compat import ChatClient, LLMError, build_payload, parse_reply
from marketplace_agent.providers import GEMINI_URL, OLLAMA_URL, make_client
from marketplace_agent.tools import TOOL_DEFINITIONS

OLLAMA = Settings(model="qwen3:8b", effort="medium", use_fallbacks=False, provider="ollama")


def completion(message: dict[str, Any], finish: str = "stop") -> dict[str, Any]:
    """Build a chat completion body.

    Args:
        message: the assistant message.
        finish: the finish_reason.

    Returns:
        A body as Ollama or Gemini send it.
    """
    return {
        "model": "qwen3:8b",
        "choices": [{"message": message, "finish_reason": finish}],
        "usage": {"prompt_tokens": 12, "completion_tokens": 7},
    }


def chat_client(*bodies: dict[str, Any], status: int = 200) -> tuple[ChatClient, list[Any]]:
    """Build a client whose server returns the bodies in order.

    Args:
        *bodies: one JSON body per request.
        status: the HTTP status of every reply.

    Returns:
        The client and the list that collects the decoded requests.
    """
    queue = list(bodies)
    seen: list[Any] = []

    def handler(request: httpx2.Request) -> httpx2.Response:
        seen.append({"auth": request.headers["authorization"], "body": json.loads(request.content)})
        return httpx2.Response(status, json=queue.pop(0))

    http = httpx2.Client(transport=httpx2.MockTransport(handler))
    return ChatClient("http://llm.test/v1/", "k", http), seen


def test_extract_plan_reads_json_from_a_chat_reply() -> None:
    """A JSON answer in a chat reply becomes a plan, and the schema is sent without extra keys."""
    client, seen = chat_client(completion({"role": "assistant", "content": draft_json()}))

    plan = extract_plan(client.beta.messages, OLLAMA, "หูฟัง ไม่เกิน 2000")

    assert plan is not None
    assert plan.max_price_satang == 200000
    body = seen[0]["body"]
    assert body["response_format"]["type"] == "json_schema"
    assert "additionalProperties" not in json.dumps(body["response_format"])
    assert body["messages"][0]["role"] == "system"
    assert seen[0]["auth"] == "Bearer k"


def test_tool_loop_round_trips_through_chat_messages() -> None:
    """A tool call and its result survive the trip through chat messages."""
    call = {
        "id": "c1",
        "type": "function",
        "function": {
            "name": "search_products",
            "arguments": json.dumps(
                {
                    "query": "headphones",
                    "min_price": None,
                    "max_price": None,
                    "in_stock_only": False,
                }
            ),
        },
    }
    client, seen = chat_client(
        completion({"role": "assistant", "content": None, "tool_calls": [call]}),
        completion({"role": "assistant", "content": "เจอหูฟัง"}),
    )

    http, _ = catalog(lambda request: httpx2.Response(200, json=P1_PAGE))
    reply = answer(client.beta.messages, http, OLLAMA, "หูฟัง")

    assert reply == "เจอหูฟัง"
    second = seen[1]["body"]["messages"]
    assert [m["role"] for m in second] == ["system", "user", "assistant", "tool"]
    assert second[2]["tool_calls"][0]["id"] == "c1"
    assert second[3]["tool_call_id"] == "c1"
    assert "strict" not in json.dumps(seen[0]["body"]["tools"])


def test_provider_extras_of_a_tool_call_are_sent_back() -> None:
    """Gemini 3 rejects the next request unless its thought_signature comes back."""
    extra = {"google": {"thought_signature": "sig"}}
    call = {
        "id": "c1",
        "function": {"name": "get_product", "arguments": "{}"},
        "extra_content": extra,
    }
    reply = parse_reply(completion({"tool_calls": [call]}, finish="tool_calls"))

    sent = build_payload(
        {
            "model": "m",
            "max_tokens": 1,
            "system": "s",
            "messages": [{"role": "assistant", "content": reply.content}],
        }
    )

    assert sent["messages"][1]["tool_calls"][0]["extra_content"] == extra


def test_tool_error_result_is_marked_in_text() -> None:
    """The chat format has no is_error flag, so the text says it."""
    messages = [
        {"role": "user", "content": "x"},
        {
            "role": "user",
            "content": [
                {"type": "tool_result", "tool_use_id": "c1", "content": "bad", "is_error": True}
            ],
        },
    ]
    payload = build_payload({"model": "m", "max_tokens": 1, "system": "s", "messages": messages})

    assert payload["messages"][-1] == {
        "role": "tool",
        "tool_call_id": "c1",
        "content": "Error: bad",
    }


def test_last_turn_forbids_tools() -> None:
    """tool_choice none is translated."""
    payload = build_payload(
        {
            "model": "m",
            "max_tokens": 1,
            "system": "s",
            "messages": [],
            "tools": TOOL_DEFINITIONS,
            "tool_choice": {"type": "none"},
        }
    )

    assert payload["tool_choice"] == "none"


def test_tool_calls_win_over_finish_reason_stop() -> None:
    """Some providers say stop although the turn holds tool calls; a missing id gets one."""
    call = {"function": {"name": "get_product", "arguments": '{"id": "p1"}'}}

    reply = parse_reply(completion({"content": "", "tool_calls": [call]}, finish="stop"))

    assert reply.stop_reason == "tool_use"
    assert reply.content[0].id == "call_0"
    assert reply.content[0].input == {"id": "p1"}


@pytest.mark.parametrize(
    ("finish", "expected"),
    [("stop", "end_turn"), ("length", "max_tokens"), ("content_filter", "refusal")],
)
def test_finish_reasons_map_to_stop_reasons(finish: str, expected: str) -> None:
    """finish_reason becomes the stop_reason the callers check.

    Args:
        finish: the provider's value.
        expected: the Messages API value.
    """
    assert parse_reply(completion({"content": "x"}, finish)).stop_reason == expected


@pytest.mark.parametrize(
    "body",
    [{}, {"choices": []}, completion({"tool_calls": [{"function": {"arguments": "{oops"}}]})],
)
def test_unreadable_replies_raise_without_quoting(body: dict[str, Any]) -> None:
    """An unusable reply raises an error that does not quote it.

    Args:
        body: a reply that cannot be read.
    """
    with pytest.raises(InvalidOutputError) as caught:
        parse_reply(body)

    assert "oops" not in str(caught.value)


def test_http_error_hides_the_body() -> None:
    """The error holds the status only, never the body."""
    client, _ = chat_client({"error": "secret user text"}, status=500)

    with pytest.raises(LLMError) as caught:
        client.create(model="m", max_tokens=1, system="s", messages=[])

    assert str(caught.value) == "model API returned 500"
    assert isinstance(caught.value, ExtractionError)


def test_load_settings_picks_a_free_default_model() -> None:
    """Each provider has its own default model and only Anthropic uses fallbacks."""
    assert load_settings({"AGENT_PROVIDER": "ollama"}).model == "qwen3:8b"
    gemini = load_settings({"AGENT_PROVIDER": "gemini"})
    assert (gemini.model, gemini.use_fallbacks) == ("gemini-3.5-flash-lite", False)
    assert load_settings({}).provider == "anthropic"


def test_load_settings_rejects_an_unknown_provider() -> None:
    """A typo fails before any request."""
    with pytest.raises(ValueError, match="AGENT_PROVIDER"):
        load_settings({"AGENT_PROVIDER": "grok"})


def test_make_client_chooses_by_provider() -> None:
    """The provider decides the endpoint."""
    ollama = make_client({"AGENT_PROVIDER": "ollama"})
    gemini = make_client({"AGENT_PROVIDER": "gemini", "GEMINI_API_KEY": "k"})

    assert ollama._url == f"{OLLAMA_URL}/chat/completions"
    assert gemini._url == f"{GEMINI_URL}/chat/completions"
    assert isinstance(ollama.beta, SimpleNamespace)


def test_gemini_needs_a_key_and_ollama_needs_a_real_url() -> None:
    """Missing or bad configuration fails with a fixed message."""
    with pytest.raises(ValueError, match="GEMINI_API_KEY"):
        make_client({"AGENT_PROVIDER": "gemini"})
    with pytest.raises(ValueError, match="OLLAMA_BASE_URL"):
        make_client({"AGENT_PROVIDER": "ollama", "OLLAMA_BASE_URL": "file:///x"})
