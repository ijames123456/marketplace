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


def stream_events(block: SimpleNamespace) -> list[SimpleNamespace]:
    """Build the stream events of one content block.

    Args:
        block: a content block of a prepared reply.

    Returns:
        A start event, then for a text block one delta per 3 characters,
        so that Thai words arrive in pieces.
    """
    start = SimpleNamespace(type="content_block_start", content_block=block)
    if block.type != "text":
        return [start]
    pieces = [block.text[i : i + 3] for i in range(0, len(block.text), 3)]
    return [start, *(SimpleNamespace(type="text", text=piece) for piece in pieces)]


class FakeStream:
    """Stands in for the context manager of messages.stream."""

    def __init__(self, reply: SimpleNamespace) -> None:
        """Remember the reply.

        Args:
            reply: the finished message.
        """
        self.reply = reply
        self.closed = False

    def __enter__(self) -> "FakeStream":
        """Open.

        Returns:
            Itself.
        """
        return self

    def __exit__(self, *exc: object) -> None:
        """Close, as the SDK closes its connection.

        Args:
            *exc: ignored.
        """
        self.closed = True

    def __iter__(self):
        """Yield the events of every block.

        Returns:
            An iterator of events.
        """
        return iter([event for block in self.reply.content for event in stream_events(block)])

    def get_final_message(self) -> SimpleNamespace:
        """Give the finished message.

        Returns:
            The prepared reply.
        """
        return self.reply


class FakeMessages:
    """Returns prepared responses in order and records the requests."""

    def __init__(self, *replies: SimpleNamespace) -> None:
        """Store the replies.

        Args:
            *replies: what create returns, one per call.
        """
        self.replies = list(replies)
        self.requests: list[dict[str, Any]] = []
        self.streams: list[FakeStream] = []

    def create(self, **kwargs: Any) -> SimpleNamespace:
        """Record a request.

        Args:
            **kwargs: Messages API parameters.

        Returns:
            The next prepared reply. IndexError means the code made one call too many.
        """
        self.requests.append(kwargs)
        return self.replies.pop(0)

    def stream(self, **kwargs: Any) -> FakeStream:
        """Record a request and stream the next reply.

        Args:
            **kwargs: Messages API parameters.

        Returns:
            The stream; it is also kept in self.streams.
        """
        self.streams.append(FakeStream(self.create(**kwargs)))
        return self.streams[-1]


class FakeClock:
    """Time that only moves when the test says so, so nothing really sleeps."""

    def __init__(self) -> None:
        """Start at zero."""
        self.now = 0.0
        self.sleeps: list[float] = []

    def __call__(self) -> float:
        """Read the time.

        Returns:
            Fake monotonic seconds.
        """
        return self.now

    def sleep(self, seconds: float) -> None:
        """Wait without waiting.

        Args:
            seconds: how long; recorded, and added to the time.
        """
        self.sleeps.append(seconds)
        self.now += seconds


class FlakyStream:
    """A stream manager whose __enter__ fails while the test still has failures to give."""

    def __init__(self, owner: "FlakyMessages", kwargs: dict[str, Any]) -> None:
        """Remember the request.

        Args:
            owner: holds the failures and the real fake behind.
            kwargs: Messages API parameters.
        """
        self.owner = owner
        self.kwargs = kwargs
        self.inner: FakeStream | None = None

    def __enter__(self) -> FakeStream:
        """Fail, or open the stream of the fake behind.

        Returns:
            The stream.
        """
        self.owner.enter_calls += 1
        if self.owner.failures:
            raise self.owner.failures.pop(0)
        self.inner = self.owner.behind.stream(**self.kwargs)
        return self.inner.__enter__()

    def __exit__(self, *exc: object) -> None:
        """Close the stream that was opened.

        Args:
            *exc: passed on.
        """
        if self.inner is not None:
            self.inner.__exit__(*exc)


class FlakyMessages:
    """Raises the given errors on the first calls, then behaves like FakeMessages."""

    def __init__(self, failures: list[Exception], behind: FakeMessages) -> None:
        """Store the script.

        Args:
            failures: raised one per call, in order.
            behind: answers once the failures are used up.
        """
        self.failures = list(failures)
        self.behind = behind
        self.enter_calls = 0

    def create(self, **kwargs: Any) -> SimpleNamespace:
        """Fail, or answer.

        Args:
            **kwargs: Messages API parameters.

        Returns:
            The next prepared reply.
        """
        self.enter_calls += 1
        if self.failures:
            raise self.failures.pop(0)
        return self.behind.create(**kwargs)

    def stream(self, **kwargs: Any) -> FlakyStream:
        """Prepare a stream.

        Args:
            **kwargs: Messages API parameters.

        Returns:
            A manager that fails when entered, while failures remain.
        """
        return FlakyStream(self, kwargs)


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
