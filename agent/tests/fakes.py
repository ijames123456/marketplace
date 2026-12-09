"""A stand-in for client.beta.messages, so tests need no key and no network."""

import json
from types import SimpleNamespace
from typing import Any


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
    """Returns a prepared response and records the requests."""

    def __init__(self, reply: SimpleNamespace) -> None:
        """Store the reply.

        Args:
            reply: what create returns.
        """
        self.reply = reply
        self.requests: list[dict[str, Any]] = []

    def create(self, **kwargs: Any) -> SimpleNamespace:
        """Record a request.

        Args:
            **kwargs: Messages API parameters.

        Returns:
            The prepared reply.
        """
        self.requests.append(kwargs)
        return self.reply
