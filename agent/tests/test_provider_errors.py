"""Bad answers and bad configuration from the free providers fail cleanly, never as a crash."""

from typing import Any

import httpx2
import pytest
from test_providers import completion

from marketplace_agent.assistant import build_turn
from marketplace_agent.cli import failure_message
from marketplace_agent.config import Settings
from marketplace_agent.extract import InvalidOutputError
from marketplace_agent.openai_compat import (
    ChatClient,
    LLMError,
    build_payload,
    parse_reply,
    to_chat_messages,
)
from marketplace_agent.providers import make_client
from marketplace_agent.tools import TOOL_DEFINITIONS

OLLAMA = Settings(model="qwen3:8b", effort="medium", use_fallbacks=False, provider="ollama")


def test_ollama_last_turn_leaves_the_tools_out() -> None:
    """Ollama ignores tool_choice none, so the model must not be offered any tool."""
    turn = build_turn(OLLAMA, [{"role": "user", "content": "x"}], last=True)

    ollama = build_payload(turn, honors_tool_choice=False)
    gemini = build_payload(turn)

    assert "tools" not in ollama
    assert "tool_choice" not in ollama
    assert gemini["tool_choice"] == "none"
    assert gemini["tools"]


def test_ollama_earlier_turns_keep_the_tools() -> None:
    """Only the last turn forbids tools."""
    turn = build_turn(OLLAMA, [{"role": "user", "content": "x"}], last=False)

    assert build_payload(turn, honors_tool_choice=False)["tools"]
    assert make_client({"AGENT_PROVIDER": "ollama"})._honors_tool_choice is False
    assert make_client({"AGENT_PROVIDER": "gemini", "GEMINI_API_KEY": "k"})._honors_tool_choice


def test_arguments_that_are_already_an_object_are_accepted() -> None:
    """Some servers decode the arguments themselves."""
    call = {"function": {"name": "get_product", "arguments": {"id": "p1"}}}

    reply = parse_reply(completion({"tool_calls": [call]}, finish="tool_calls"))

    assert reply.content[0].input == {"id": "p1"}


@pytest.mark.parametrize("arguments", [7, [1], "[1]"])
def test_arguments_of_the_wrong_type_raise_invalid_output(arguments: Any) -> None:
    """A number or a list is not a set of arguments.

    Args:
        arguments: a value a provider might send.
    """
    call = {"function": {"name": "get_product", "arguments": arguments}}

    with pytest.raises(InvalidOutputError):
        parse_reply(completion({"tool_calls": [call]}))


@pytest.mark.parametrize(
    "body",
    [
        [],
        {"choices": "x"},
        {"choices": [None]},
        {"choices": [{"message": None}]},
        {"choices": [{"message": "text"}]},
        completion({"content": ["part"]}),
        completion({"content": "x", "tool_calls": {"a": 1}}),
        completion({"tool_calls": ["not a dict"]}),
        completion({"tool_calls": [{"function": None}]}),
    ],
)
def test_wrong_shapes_raise_invalid_output(body: Any) -> None:
    """Every malformed reply becomes InvalidOutputError, which the CLI reports.

    Args:
        body: a malformed chat completion.
    """
    with pytest.raises(InvalidOutputError):
        parse_reply(body)


def test_bad_usage_counts_become_zero() -> None:
    """A strange usage block must not break the cost log."""
    body = completion({"content": "x"})
    body["usage"] = {"prompt_tokens": "12", "completion_tokens": True}

    reply = parse_reply(body)

    assert (reply.usage.input_tokens, reply.usage.output_tokens) == (0, 0)
    assert parse_reply({**body, "usage": "none"}).usage.input_tokens == 0


def test_two_calls_and_text_round_trip_in_order() -> None:
    """One assistant turn with text and two calls, then two results, keep their order."""
    reply = parse_reply(
        completion(
            {
                "content": "looking",
                "tool_calls": [
                    {"id": "a", "function": {"name": "get_product", "arguments": '{"id":"p1"}'}},
                    {"id": "b", "function": {"name": "get_product", "arguments": '{"id":"p2"}'}},
                ],
            }
        )
    )
    results = [
        {"type": "tool_result", "tool_use_id": "a", "content": "one", "is_error": False},
        {"type": "tool_result", "tool_use_id": "b", "content": "two", "is_error": True},
    ]

    chat = to_chat_messages(
        "s",
        [
            {"role": "user", "content": "q"},
            {"role": "assistant", "content": reply.content},
            {"role": "user", "content": results},
        ],
    )

    assert chat[2]["content"] == "looking"
    assert [call["id"] for call in chat[2]["tool_calls"]] == ["a", "b"]
    assert [(m["tool_call_id"], m["content"]) for m in chat[3:]] == [
        ("a", "one"),
        ("b", "Error: two"),
    ]


def test_transport_errors_do_not_show_the_url() -> None:
    """A timeout becomes LLMError with the class name only."""

    def handler(request: httpx2.Request) -> httpx2.Response:
        raise httpx2.ReadTimeout("secret-host.example timed out", request=request)

    http = httpx2.Client(transport=httpx2.MockTransport(handler))
    client = ChatClient("https://secret-host.example/v1", "k", http)

    with pytest.raises(LLMError) as caught:
        client.create(model="m", max_tokens=1, system="s", messages=[])

    assert str(caught.value) == "model API unreachable: ReadTimeout"


def test_invalid_url_is_reported_as_unreachable() -> None:
    """InvalidURL is not an HTTPError, so it needs its own branch."""

    def handler(request: httpx2.Request) -> httpx2.Response:
        raise httpx2.InvalidURL("http://secret-host:abc")

    http = httpx2.Client(transport=httpx2.MockTransport(handler))

    with pytest.raises(LLMError) as caught:
        ChatClient("https://x.test/v1", "k", http).create(
            model="m", max_tokens=1, system="s", messages=[]
        )

    assert str(caught.value) == "model API unreachable: InvalidURL"


@pytest.mark.parametrize("body", [b"\xff\xfe", b"[" * 100000])
def test_undecodable_answers_raise_invalid_output(body: bytes) -> None:
    """Bytes that are not UTF-8, or JSON nested too deep, do not crash or leak.

    Args:
        body: a response body that cannot be decoded.
    """
    http = httpx2.Client(
        transport=httpx2.MockTransport(lambda r: httpx2.Response(200, content=body))
    )

    with pytest.raises(InvalidOutputError) as caught:
        ChatClient("https://x.test/v1", "k", http).create(
            model="m", max_tokens=1, system="s", messages=[]
        )

    assert str(caught.value) == "the model API answer is not JSON"


def test_stream_gives_the_whole_text_as_one_event() -> None:
    """The chat page loop needs stream(); a free provider answers in one piece."""
    body = completion({"content": "สวัสดี"})
    http = httpx2.Client(transport=httpx2.MockTransport(lambda r: httpx2.Response(200, json=body)))
    messages = ChatClient("https://x.test/v1", "k", http).beta.messages

    with messages.stream(model="m", max_tokens=1, system="s", messages=[]) as stream:
        events = list(stream)
        final = stream.get_final_message()

    assert [(e.type, e.text) for e in events] == [("text", "สวัสดี")]
    assert final.stop_reason == "end_turn"


def test_stream_sends_nothing_before_the_with_block() -> None:
    """A stream that is never entered makes no request and has no reply."""
    seen: list[httpx2.Request] = []

    def handler(request: httpx2.Request) -> httpx2.Response:
        seen.append(request)
        return httpx2.Response(500)

    http = httpx2.Client(transport=httpx2.MockTransport(handler))
    stream = ChatClient("https://x.test/v1", "k", http).stream(model="m")

    with pytest.raises(RuntimeError):
        stream.get_final_message()
    assert seen == []


def test_non_json_answer_raises_invalid_output() -> None:
    """A 200 with a body that is not JSON is reported, not raised raw."""
    http = httpx2.Client(
        transport=httpx2.MockTransport(lambda r: httpx2.Response(200, text="<html>"))
    )

    with pytest.raises(InvalidOutputError):
        ChatClient("https://x.test/v1", "k", http).create(
            model="m", max_tokens=1, system="s", messages=[]
        )


@pytest.mark.parametrize("url", ["http://", "http://host:abc", "ftp://host", "localhost:11434"])
def test_ollama_url_must_be_a_real_http_url(url: str) -> None:
    """A malformed URL fails at start-up with a fixed message.

    Args:
        url: a bad OLLAMA_BASE_URL.
    """
    with pytest.raises(ValueError, match="OLLAMA_BASE_URL"):
        make_client({"AGENT_PROVIDER": "ollama", "OLLAMA_BASE_URL": url})


def test_failure_message_names_the_status() -> None:
    """A bad key (401), a retired model (404) and a rate limit (429) read differently."""
    assert failure_message(LLMError("model API returned 404")) == (
        "request failed: model API returned 404"
    )
    assert failure_message(InvalidOutputError("x")) == "request failed: InvalidOutputError"


def test_success_codes_other_than_200_are_accepted() -> None:
    """The check is is_success, as the docstring says."""
    body = completion({"content": "x"})
    http = httpx2.Client(transport=httpx2.MockTransport(lambda r: httpx2.Response(201, json=body)))

    reply = ChatClient("https://x.test/v1", "k", http).create(
        model="m", max_tokens=1, system="s", messages=[], tools=TOOL_DEFINITIONS
    )

    assert reply.stop_reason == "end_turn"
