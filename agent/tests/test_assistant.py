"""The tool loop and the tools, with a scripted model and a fake catalog."""

import inspect
import json
import logging
import os
from types import SimpleNamespace

import anthropic
import httpx2
import pytest
from fakes import P1, P1_PAGE, FakeMessages, catalog, response, search_call, tool_turn

from marketplace_agent.ask import main
from marketplace_agent.assistant import (
    MAX_MODEL_CALLS,
    LoopLimitError,
    answer,
    build_turn,
)
from marketplace_agent.catalog_api import make_http_client
from marketplace_agent.config import Settings, load_api_url
from marketplace_agent.extract import ExtractionError, RefusedError, TruncatedError
from marketplace_agent.tools import SEARCH_TOOL, run_tool, search_params, search_tool

SETTINGS = Settings(model="claude-opus-5-5", effort="medium", use_fallbacks=True)
CANARY = "canary-secret-text"


def test_search_then_answer() -> None:
    """Two calls in one turn run, and both results go back in one user message."""
    first = tool_turn(search_call("a", "headphones"), search_call("b", "หูฟัง"))
    messages = FakeMessages(first, response("เจอ 1 รายการ"))
    http, seen = catalog(lambda request: httpx2.Response(200, json=P1_PAGE))
    assert answer(messages, http, SETTINGS, "หาหูฟังไม่เกิน 2,000 บาท") == "เจอ 1 รายการ"
    user, model_turn, results = messages.requests[1]["messages"]
    assert user["role"] == "user"
    assert model_turn["content"] == first.content
    assert [block["tool_use_id"] for block in results["content"]] == ["a", "b"]
    assert "1,890.00" in results["content"][0]["content"]
    assert "noise cancelling" not in results["content"][0]["content"]  # the description
    assert [request.method for request in seen] == ["GET", "GET"]
    assert all(request.url.params["max_price_satang"] == "200000" for request in seen)


def test_search_params_leave_out_empty_filters() -> None:
    """Only what the model asked for is sent."""
    raw = {"query": " ", "min_price": None, "max_price": None, "in_stock_only": False}
    assert search_params(raw) == {"limit": "10"}


@pytest.mark.parametrize(
    "changes",
    [
        {"extra": CANARY},
        {"in_stock_only": "true"},
        {"query": "ก" * 101},
        {"max_price": CANARY},
        {"max_price": "0"},
        {"min_price": "3000", "max_price": "2000"},
    ],
)
def test_bad_tool_input_sends_nothing(changes: dict[str, object]) -> None:
    """Invalid input becomes an error result before any request.

    Args:
        changes: the bad fields.
    """
    call = search_call("a", "headphones")
    call.input = {**call.input, **changes}
    http, seen = catalog(lambda request: httpx2.Response(200, json=P1_PAGE))
    result = run_tool(call, http)
    assert result["is_error"] is True
    assert CANARY not in result["content"]
    assert seen == []


def raise_timeout(request: httpx2.Request) -> httpx2.Response:
    """Act like an API that does not answer.

    Args:
        request: the request.

    Raises:
        httpx2.ConnectTimeout: always.
    """
    raise httpx2.ConnectTimeout("slow", request=request)


@pytest.mark.parametrize(
    "reply",
    [
        lambda request: httpx2.Response(500, text=CANARY),
        lambda request: httpx2.Response(302, headers={"location": "https://elsewhere.test"}),
        lambda request: httpx2.Response(200, text=CANARY),
        lambda request: httpx2.Response(200, json={}),
        raise_timeout,
    ],
)
def test_catalog_failures_do_not_crash(reply) -> None:
    """The model is told, and still gets to answer.

    Args:
        reply: how the fake API behaves.
    """
    messages = FakeMessages(tool_turn(search_call("a", "x")), response("ค้นไม่ได้"))
    http, seen = catalog(reply)
    assert answer(messages, http, SETTINGS, "x") == "ค้นไม่ได้"
    result = messages.requests[1]["messages"][-1]["content"][0]
    assert result["is_error"] is True
    assert CANARY not in result["content"]
    assert len(seen) == 1


def call_of(name: str, tool_input: dict[str, object]) -> SimpleNamespace:
    """Build a tool_use block.

    Args:
        name: tool name.
        tool_input: its input.

    Returns:
        The block.
    """
    return SimpleNamespace(type="tool_use", id="a", name=name, input=tool_input)


def test_get_product() -> None:
    """A known ID is read with one GET."""
    http, seen = catalog(lambda request: httpx2.Response(200, json=P1))
    result = run_tool(call_of("get_product", {"id": "p1"}), http)
    assert json.loads(result["content"])["price_baht"] == "1,890.00"
    assert seen[0].url.path == "/products/p1"
    assert "description" not in json.loads(result["content"])


@pytest.mark.parametrize("bad", ["../cart", "p1?x=1", "a/b", "", "p" * 65])
def test_get_product_rejects_other_paths(bad: str) -> None:
    """An ID cannot reach another endpoint.

    Args:
        bad: the proposed ID.
    """
    http, seen = catalog(lambda request: httpx2.Response(200, json=P1))
    assert run_tool(call_of("get_product", {"id": bad}), http)["is_error"] is True
    assert seen == []


def test_get_product_not_found() -> None:
    """404 has its own message."""
    http, _ = catalog(lambda request: httpx2.Response(404, json={}))
    result = run_tool(call_of("get_product", {"id": "p9"}), http)
    assert (result["is_error"], result["content"]) == (True, "product not found")


def test_unknown_tool(caplog: pytest.LogCaptureFixture) -> None:
    """A made-up name is refused and not logged.

    Args:
        caplog: captured log records.
    """
    caplog.set_level(logging.INFO)
    http, seen = catalog(lambda request: httpx2.Response(200, json=P1_PAGE))
    assert run_tool(call_of(CANARY, {}), http)["is_error"] is True
    assert seen == []
    assert CANARY not in caplog.text


def test_loop_stops() -> None:
    """The last call forbids tools; a model that insists ends in an error."""
    turns = [tool_turn(search_call(str(n), "x")) for n in range(MAX_MODEL_CALLS)]
    messages = FakeMessages(*turns)
    http, seen = catalog(lambda request: httpx2.Response(200, json=P1_PAGE))
    with pytest.raises(LoopLimitError):
        answer(messages, http, SETTINGS, "x")
    choices = [request.get("tool_choice") for request in messages.requests]
    assert choices == [None, None, None, {"type": "none"}]
    assert len(seen) == MAX_MODEL_CALLS - 1


def test_too_many_calls_in_one_turn() -> None:
    """Three run; the rest get an error result, so every id is answered."""
    turn = tool_turn(*(search_call(str(n), "x") for n in range(5)))
    messages = FakeMessages(turn, response("ok"))
    http, seen = catalog(lambda request: httpx2.Response(200, json=P1_PAGE))
    answer(messages, http, SETTINGS, "x")
    results = messages.requests[1]["messages"][-1]["content"]
    assert len(seen) == 3
    assert [block["is_error"] for block in results] == [False, False, False, True, True]


@pytest.mark.parametrize(
    ("stop_reason", "error"),
    [
        ("refusal", RefusedError),
        ("max_tokens", TruncatedError),
        ("pause_turn", ExtractionError),
        ("tool_use", ExtractionError),
    ],
)
def test_unusable_turns(stop_reason: str, error: type[Exception]) -> None:
    """Unfinished turns and a tool_use turn without calls are errors.

    Args:
        stop_reason: of the reply.
        error: the expected exception.
    """
    http, _ = catalog(lambda request: httpx2.Response(200, json=P1_PAGE))
    with pytest.raises(error):
        answer(FakeMessages(response("x", stop_reason)), http, SETTINGS, "x")


def test_nothing_secret_is_logged(caplog: pytest.LogCaptureFixture) -> None:
    """Neither the question, the query, product names nor the answer reach the log.

    Args:
        caplog: captured log records.
    """
    caplog.set_level(logging.DEBUG)
    page = {**P1_PAGE, "items": [{**P1, "name": CANARY}]}
    http, _ = catalog(lambda request: httpx2.Response(200, json=page))
    messages = FakeMessages(tool_turn(search_call("a", CANARY)), response(CANARY))
    answer(messages, http, SETTINGS, CANARY)
    assert CANARY not in caplog.text
    assert "tool=search_products outcome=ok" in caplog.text
    assert "input_tokens=300" in caplog.text


def test_request_shape() -> None:
    """Strict tools, no rejected parameters, and the installed SDK knows every name."""
    request = build_turn(SETTINGS, [], last=True)
    assert all(tool["strict"] for tool in request["tools"])
    assert not {"thinking", "temperature", "top_p"} & request.keys()
    assert "tool_choice" not in build_turn(SETTINGS, [], last=False)
    client = anthropic.Anthropic(api_key="not-a-real-key")
    parameters = inspect.signature(client.beta.messages.create).parameters
    assert set(request) <= set(parameters)
    assert request["fallbacks"] == "default"


def test_search_schema_matches_its_model() -> None:
    """The model is told exactly the fields the code accepts."""
    schema = SEARCH_TOOL["input_schema"]
    fields = {"query", "min_price", "max_price", "in_stock_only"}
    assert set(schema["properties"]) == fields == set(schema["required"])
    assert schema["additionalProperties"] is False


def client_with(*replies: SimpleNamespace) -> SimpleNamespace:
    """Build a fake Anthropic client.

    Args:
        *replies: what the model answers, in order.

    Returns:
        An object with beta.messages.
    """
    return SimpleNamespace(beta=SimpleNamespace(messages=FakeMessages(*replies)))


def test_command(capsys: pytest.CaptureFixture[str]) -> None:
    """The command prints the answer even when the API is down.

    Args:
        capsys: captured output.
    """
    client = client_with(tool_turn(search_call("a", "x")), response("ค้นไม่ได้"))
    code = main(["x"], lambda: client, lambda url: catalog(raise_timeout)[0])
    assert code == 0
    assert capsys.readouterr().out.strip() == "ค้นไม่ได้"


def test_command_rejects_a_bad_api_url(monkeypatch: pytest.MonkeyPatch) -> None:
    """Only http and https addresses.

    Args:
        monkeypatch: environment patcher.
    """
    monkeypatch.setenv("MARKETPLACE_API_URL", "ftp://example.test")
    assert main(["x"], lambda: client_with(), make_http_client) == 1


def test_http_client_does_not_follow_redirects() -> None:
    """A redirect must not send the query to another host."""
    with make_http_client("https://api.test") as http:
        assert http.follow_redirects is False


def test_sdk_debug_logging_is_overridden() -> None:
    """ANTHROPIC_LOG=debug must not make the SDK or HTTP library log the request."""
    for name in ("anthropic", "httpx2"):
        logging.getLogger(name).setLevel(logging.DEBUG)
    client = client_with(response("ok"))
    main(["x"], lambda: client, lambda url: catalog(raise_timeout)[0])
    assert not logging.getLogger("anthropic").isEnabledFor(logging.DEBUG)
    assert not logging.getLogger("httpx2").isEnabledFor(logging.INFO)


def test_api_url_default_and_trailing_slash() -> None:
    """Empty means the local API."""
    assert load_api_url({}) == "http://localhost:8080"
    assert load_api_url({"MARKETPLACE_API_URL": "https://api.test/"}) == "https://api.test"


@pytest.mark.skipif(not os.environ.get("MARKETPLACE_E2E_URL"), reason="no running API")
def test_search_against_the_real_api() -> None:
    """The seeded Go API answers the headphone search (no model involved)."""
    raw = {"query": "headphones", "min_price": None, "max_price": "2000", "in_stock_only": False}
    with make_http_client(os.environ["MARKETPLACE_E2E_URL"]) as http:
        products = json.loads(search_tool(http, raw))["products"]
    assert [product["id"] for product in products] == ["p1"]
