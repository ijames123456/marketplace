"""A stand-in for client.beta.messages, so tests need no key and no network."""

import json
from collections.abc import Callable
from types import SimpleNamespace
from typing import Any

import httpx2


def draft_json(**changes: Any) -> str:
    """Build a model answer.

    Args:
        **changes: fields that differ from the headphone search.

    Returns:
        The answer as JSON text.
    """
    draft = {
        "is_product_search": True,
        "search_terms": ["headphones", "หูฟัง"],
        "currency": "THB",
        "min_price": None,
        "max_price": "2000",
        "in_stock_only": False,
        "unsupported": [],
    }
    return json.dumps({**draft, **changes}, ensure_ascii=False)


def response(text: str, stop_reason: str = "end_turn") -> SimpleNamespace:
    """Build a response with a leading thinking block, as the real model sends.

    Args:
        text: the answer text.
        stop_reason: why the turn ended.

    Returns:
        An object with the attributes the code reads.
    """
    return SimpleNamespace(
        model="claude-opus-5-5",
        stop_reason=stop_reason,
        content=[
            SimpleNamespace(type="thinking", thinking=""),
            SimpleNamespace(type="text", text=text),
        ],
        usage=SimpleNamespace(input_tokens=300, output_tokens=80),
    )


class FakeMessages:
    """Returns prepared responses in order and records the requests."""

    def __init__(self, *replies: SimpleNamespace) -> None:
        """Store the replies.

        Args:
            *replies: what create returns, one per call.
        """
        self.replies = list(replies)
        self.requests: list[dict[str, Any]] = []

    def create(self, **kwargs: Any) -> SimpleNamespace:
        """Record a request.

        Args:
            **kwargs: Messages API parameters.

        Returns:
            The next prepared reply. IndexError means the code made one call too many.
        """
        self.requests.append(kwargs)
        return self.replies.pop(0)


P1 = {
    "id": "p1",
    "name": "Wireless Headphones",
    "description": "Bluetooth, noise cancelling",
    "price_satang": 189000,
    "stock": 5,
    "in_stock": True,
}
P1_PAGE = {"items": [P1], "next_cursor": None}


def search_call(call_id: str, query: str) -> SimpleNamespace:
    """Build a search_products call for at most 2,000 baht.

    Args:
        call_id: the tool_use id.
        query: the keyword.

    Returns:
        A tool_use block.
    """
    tool_input = {"query": query, "min_price": None, "max_price": "2000", "in_stock_only": False}
    return SimpleNamespace(type="tool_use", id=call_id, name="search_products", input=tool_input)


def tool_turn(*calls: SimpleNamespace) -> SimpleNamespace:
    """Build a response that asks for tools.

    Args:
        *calls: tool_use blocks.

    Returns:
        A response with a leading thinking block and stop_reason "tool_use".
    """
    turn = response("", "tool_use")
    turn.content = [turn.content[0], *calls]
    return turn


def catalog(
    handler: Callable[[httpx2.Request], httpx2.Response],
) -> tuple[httpx2.Client, list[httpx2.Request]]:
    """Build an API client that never touches the network.

    Args:
        handler: answers each request.

    Returns:
        The client and the list of requests it receives.
    """
    seen: list[httpx2.Request] = []

    def record(request: httpx2.Request) -> httpx2.Response:
        """Remember a request and answer it.

        Args:
            request: what the code sent.

        Returns:
            The handler's response.
        """
        seen.append(request)
        return handler(request)

    transport = httpx2.MockTransport(record)
    return httpx2.Client(base_url="https://api.test", transport=transport), seen
