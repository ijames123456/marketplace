"""The chat server on a real loopback socket, with a scripted model and a fake API."""

import json
import logging
import os
import select
import socket
import struct
import threading
import time
from collections.abc import Iterator
from contextlib import contextmanager
from http.client import HTTPConnection
from io import BytesIO
from typing import Any

import httpx2
import pytest
from fakes import P1_PAGE, FakeMessages, FakeStream, FlakyMessages, catalog, response

from marketplace_agent import server as chat_server
from marketplace_agent.chat_events import DONE, ClientGone
from marketplace_agent.config import Settings, load_agent_addr
from marketplace_agent.openai_compat import LLMError
from marketplace_agent.ratelimit import TokenBucketLimiter
from marketplace_agent.retry import RetryPolicy
from marketplace_agent.server import ChatDeps, ChatServer, make_sink, peer_left
from marketplace_agent.session import session_token

SETTINGS = Settings(model="claude-opus-5-5", effort="medium", use_fallbacks=True)
GOOD_HEADERS = {"Content-Type": "application/json", "Cookie": "__Host-session=canary-token"}
BODY = json.dumps({"text": "canary-question"}).encode()
USER = {"id": "u1", "email": "a@example.com"}


def logged_in(request: httpx2.Request) -> httpx2.Response:
    """Answer GET /me for a valid session, and try to plant a cookie.

    Args:
        request: the request.

    Returns:
        The user.
    """
    return httpx2.Response(200, json=USER, headers={"set-cookie": "planted=1"})


@contextmanager
def running(
    messages: Any, me=logged_in, **extra: Any
) -> Iterator[tuple[ChatServer, list[httpx2.Request]]]:
    """Run a server on a free port for one test.

    Args:
        messages: the scripted model.
        me: answers GET /me.
        **extra: more ChatDeps fields, such as limiter or retry.

    Yields:
        The server and the requests sent to /me.
    """
    auth_http, seen = catalog(me)
    tools_http, _ = catalog(lambda request: httpx2.Response(200, json=P1_PAGE))
    deps = ChatDeps(messages, tools_http, auth_http, SETTINGS, **extra)
    server = ChatServer(("127.0.0.1", 0), deps)
    threading.Thread(target=server.serve_forever, args=(0.01,), daemon=True).start()
    try:
        yield server, seen
    finally:
        server.shutdown()
        server.server_close()


def send(
    server: ChatServer,
    headers: dict[str, str] = GOOD_HEADERS,
    body: bytes = BODY,
    method: str = "POST",
    path: str = "/chat",
) -> tuple[int, str, Any]:
    """Send one request and read the whole answer.

    Args:
        server: the running server.
        headers: request headers.
        body: request body.
        method: HTTP method.
        path: request path.

    Returns:
        Status, body text and response headers.
    """
    connection = HTTPConnection("127.0.0.1", server.server_port, timeout=10)
    connection.request(method, path, body, headers)
    reply = connection.getresponse()
    text = reply.read().decode()
    connection.close()
    return reply.status, text, reply.headers


def events(body: str) -> list[dict[str, Any]]:
    """Parse the data frames of a stream.

    Args:
        body: the response text.

    Returns:
        The events in order.
    """
    return [json.loads(line[6:]) for line in body.split("\n\n") if line.startswith("data: ")]


def test_streams_an_answer(caplog: pytest.LogCaptureFixture) -> None:
    """Text then done, with stream headers, and nothing private in the log.

    Args:
        caplog: captured log records.
    """
    caplog.set_level(logging.DEBUG)
    with running(FakeMessages(response("canary-answer"))) as (server, seen):
        status, body, headers = send(server)
        assert not server.deps.tools_http.cookies
        assert not server.deps.auth_http.cookies
    assert status == 200
    assert headers["Content-Type"].startswith("text/event-stream")
    assert headers["Cache-Control"] == "no-store"
    assert "Python" not in headers["Server"]
    assert "".join(event.get("text", "") for event in events(body)) == "canary-answer"
    assert events(body)[-1] == DONE
    assert seen[0].headers["cookie"] == "__Host-session=canary-token"
    assert "canary" not in caplog.text
    assert "chat outcome=ok" in caplog.text


@pytest.mark.parametrize(
    ("changes", "body", "status"),
    [
        ({"Cookie": ""}, BODY, 401),
        ({"Cookie": "__Host-session=a b"}, BODY, 401),
        ({"Sec-Fetch-Site": "cross-site"}, BODY, 403),
        ({"Sec-Fetch-Site": "same-site"}, BODY, 403),
        ({"Origin": "https://evil.test"}, BODY, 403),
        # DNS rebinding: same-origin to the browser, but the Host is not ours.
        ({"Host": "evil.test", "Sec-Fetch-Site": "same-origin"}, BODY, 403),
        ({"Content-Type": "text/plain"}, BODY, 415),
        ({}, b"x" * 4097, 413),
        ({"Content-Length": "1" * 5000}, BODY, 413),
        ({}, b"not json", 400),
        ({}, b'{"text":"a","model":"b"}', 400),
        ({}, b'{"text":"  "}', 400),
        ({}, json.dumps({"text": "a" * 501}).encode(), 400),
    ],
)
def test_refused_before_any_model_call(changes: dict[str, str], body: bytes, status: int) -> None:
    """A refused request costs nothing.

    Args:
        changes: headers that differ from a good request.
        body: request body.
        status: expected answer.
    """
    messages = FakeMessages()
    with running(messages) as (server, _):
        got, text, headers = send(server, {**GOOD_HEADERS, **changes}, body)
    assert got == status
    assert headers["Content-Type"] == "application/problem+json"
    assert json.loads(text)["status"] == status
    assert messages.requests == []


def test_missing_length_method_and_path() -> None:
    """411, 405 and 404."""
    with running(FakeMessages()) as (server, _):
        connection = HTTPConnection("127.0.0.1", server.server_port, timeout=10)
        connection.putrequest("POST", "/chat")
        connection.putheader("Content-Type", "application/json")
        connection.endheaders()
        assert connection.getresponse().status == 411
        connection.close()
        assert send(server, body=b"", method="GET")[0] == 405
        assert send(server, path="/other")[0] == 404


def api_down(request: httpx2.Request) -> httpx2.Response:
    """Act like an API that does not answer.

    Args:
        request: the request.

    Raises:
        httpx2.ConnectError: always.
    """
    raise httpx2.ConnectError("down", request=request)


@pytest.mark.parametrize(
    ("me", "status"),
    [
        (lambda request: httpx2.Response(401), 401),
        (lambda request: httpx2.Response(500), 503),
        (lambda request: httpx2.Response(200, json={}), 503),
        (api_down, 503),
    ],
)
def test_session_check(me, status: int) -> None:
    """Fail closed when the session is wrong or cannot be checked.

    Args:
        me: how GET /me behaves.
        status: expected answer.
    """
    messages = FakeMessages()
    with running(messages, me) as (server, _):
        assert send(server)[0] == status
    assert messages.requests == []


def test_same_origin_browser_through_the_proxy() -> None:
    """What a browser on the Vite dev server sends is accepted."""
    headers = {**GOOD_HEADERS, "Host": "localhost:5173", "Origin": "http://localhost:5173"}
    with running(FakeMessages(response("ok"))) as (server, _):
        assert send(server, headers)[0] == 200


def test_failure_is_an_event_and_frees_the_slot(monkeypatch: pytest.MonkeyPatch) -> None:
    """A refusal ends the stream with its code, and the only slot is free again.

    Args:
        monkeypatch: patches the slot count.
    """
    monkeypatch.setattr(chat_server, "MAX_CONCURRENT_CHATS", 1)
    messages = FakeMessages(response("x", "refusal"), response("ok"))
    with running(messages) as (server, _):
        assert events(send(server)[1])[-1] == {"type": "error", "code": "refused"}
        assert events(send(server)[1])[-1] == DONE


class HeldStream(FakeStream):
    """A stream that waits for the test before it yields."""

    def __init__(self) -> None:
        """Prepare a long answer and the events the test uses."""
        super().__init__(response("a" * 30000))
        self.started = threading.Event()
        self.release = threading.Event()
        self.done = threading.Event()

    def __iter__(self) -> Iterator[Any]:
        """Wait, then yield every event.

        Yields:
            The events of the reply.
        """
        self.started.set()
        self.release.wait(10)
        yield from super().__iter__()

    def __exit__(self, *exc: object) -> None:
        """Record that the server closed the stream.

        Args:
            *exc: ignored.
        """
        super().__exit__()
        self.done.set()


class HeldMessages(FakeMessages):
    """Gives out one held stream."""

    def __init__(self) -> None:
        """Create the stream."""
        super().__init__()
        self.held = HeldStream()

    def stream(self, **kwargs: Any) -> HeldStream:
        """Record the request.

        Args:
            **kwargs: Messages API parameters.

        Returns:
            The held stream.
        """
        self.requests.append(kwargs)
        return self.held


def test_busy(monkeypatch: pytest.MonkeyPatch) -> None:
    """Over the cap, another shopper's request is refused instead of queued.

    Args:
        monkeypatch: patches the slot count.
    """
    monkeypatch.setattr(chat_server, "MAX_CONCURRENT_CHATS", 1)
    messages = HeldMessages()
    with running(messages, user_is_token) as (server, _):
        first = threading.Thread(target=send, args=(server, as_shopper("a")))
        first.start()
        assert messages.held.started.wait(10)
        assert send(server, as_shopper("b"))[0] == 503
        messages.held.release.set()
        first.join(10)
    assert len(messages.requests) == 1


def test_one_question_at_a_time_per_user() -> None:
    """A second question from the same shopper is refused while the first streams."""
    messages = HeldMessages()
    with running(messages) as (server, _):
        first = threading.Thread(target=send, args=(server,))
        first.start()
        assert messages.held.started.wait(10)
        status, _, headers = send(server)
        assert status == 429
        assert headers["Content-Type"] == "application/problem+json"
        messages.held.release.set()
        first.join(10)
        assert server.active_users == set()
    assert len(messages.requests) == 1


def as_shopper(name: str) -> dict[str, str]:
    """Build the headers of one shopper.

    Args:
        name: the session token, which is also the user ID in these tests.

    Returns:
        Request headers.
    """
    return {**GOOD_HEADERS, "Cookie": f"__Host-session={name}"}


def user_is_token(request: httpx2.Request) -> httpx2.Response:
    """Answer GET /me with a user whose ID is the token.

    Args:
        request: GET /me.

    Returns:
        The user.
    """
    return httpx2.Response(200, json={"id": request.headers["cookie"].split("=", 1)[1]})


def test_the_limit_is_per_shopper() -> None:
    """Only the same shopper is refused with 429, and the claim is kept by name."""
    messages = HeldMessages()
    with running(messages, user_is_token) as (server, _):
        first = threading.Thread(target=send, args=(server, as_shopper("a")))
        first.start()
        assert messages.held.started.wait(10)
        assert send(server, as_shopper("a"))[0] == 429
        assert server.active_users == {"a"}
        messages.held.release.set()
        first.join(10)


def test_the_claim_is_freed_after_a_failure() -> None:
    """A refusal by the model does not leave the shopper locked out."""
    messages = FakeMessages(response("x", "refusal"), response("ok"))
    with running(messages) as (server, _):
        assert events(send(server)[1])[-1]["type"] == "error"
        assert server.active_users == set()
        assert events(send(server)[1])[-1] == DONE


def raw_request() -> bytes:
    """Build a good POST /chat as bytes, for a socket the test controls.

    Returns:
        The request.
    """
    headers = {"Host": "localhost", **GOOD_HEADERS, "Content-Length": str(len(BODY))}
    head = "".join(f"{name}: {value}\r\n" for name, value in headers.items())
    return f"POST /chat HTTP/1.1\r\n{head}\r\n".encode() + BODY


def test_closed_browser_closes_the_model_stream(caplog: pytest.LogCaptureFixture) -> None:
    """After the client resets the connection, the model stream is closed.

    Args:
        caplog: captured log records.
    """
    caplog.set_level(logging.INFO)
    messages = HeldMessages()
    with running(messages) as (server, _):
        client = socket.create_connection(("127.0.0.1", server.server_port), timeout=10)
        client.sendall(raw_request())
        assert messages.held.started.wait(10)
        # Linger 0 makes close send a reset, so a later write fails for certain.
        # The struct is two shorts on Windows and two ints elsewhere.
        layout = "HH" if os.name == "nt" else "ii"
        client.setsockopt(socket.SOL_SOCKET, socket.SO_LINGER, struct.pack(layout, 1, 0))
        client.close()
        messages.held.release.set()
        assert messages.held.done.wait(10)
    assert messages.held.closed
    assert "chat outcome=client_gone" in caplog.text


class BrokenPipe(BytesIO):
    """A response body that cannot be written."""

    def __init__(self, error: OSError) -> None:
        """Choose the failure.

        Args:
            error: raised on write.
        """
        super().__init__()
        self.error = error

    def write(self, data: bytes) -> int:
        """Fail.

        Args:
            data: ignored.

        Raises:
            OSError: always.
        """
        raise self.error


@pytest.mark.parametrize(
    "error", [ConnectionResetError(), ConnectionAbortedError(), BrokenPipeError(), TimeoutError()]
)
def test_write_failure_means_client_gone(error: OSError) -> None:
    """Every way a write can fail stops the answer.

    Args:
        error: the failure.
    """
    with pytest.raises(ClientGone):
        make_sink(BrokenPipe(error))(DONE)


@pytest.mark.parametrize(
    "header",
    [
        "__Host-session=abc",
        'prefs={"a":1}; __Host-session=abc',
        'a=b c; x="y; __Host-session=abc',
    ],
)
def test_other_cookies_do_not_hide_the_session(header: str) -> None:
    """A strange cookie from another app on localhost does not log the shopper out.

    Args:
        header: the Cookie header.
    """
    assert session_token(header) == "abc"


@pytest.mark.parametrize("address", ["0.0.0.0:8090", "example.com:80", "::1:8090", "localhost"])
def test_only_loopback(address: str) -> None:
    """The server cannot be exposed by configuration.

    Args:
        address: AGENT_ADDR.
    """
    with pytest.raises(ValueError):
        load_agent_addr({"AGENT_ADDR": address})


@pytest.mark.parametrize("address", ["127.0.0.1:0", "127.0.0.1:65536", "localhost:99999"])
def test_port_must_be_in_range(address: str) -> None:
    """Port 0 or above 65535 is a typo, not a choice.

    Args:
        address: AGENT_ADDR.
    """
    with pytest.raises(ValueError):
        load_agent_addr({"AGENT_ADDR": address})


def test_default_address() -> None:
    """Empty means the loopback default."""
    assert load_agent_addr({}) == ("127.0.0.1", 8090)


def slow_limiter(capacity: int) -> TokenBucketLimiter:
    """Build a limiter that effectively never refills during a test.

    Args:
        capacity: the burst size.

    Returns:
        The limiter.
    """
    return TokenBucketLimiter(capacity, 1 / 3600, 100)


def test_too_many_questions_get_429_with_retry_after() -> None:
    """After the burst the shopper is refused and told when to come back; no model call."""
    messages = FakeMessages(response("one"))
    with running(messages, limiter=slow_limiter(1)) as (server, _):
        assert events(send(server)[1])[-1] == DONE
        status, _, headers = send(server)
    assert status == 429
    assert 3500 <= int(headers["Retry-After"]) <= 3600
    assert len(messages.requests) == 1


def test_a_busy_refusal_spends_no_token(monkeypatch: pytest.MonkeyPatch) -> None:
    """A 503 happens before the token is taken, so the shopper may ask again.

    Args:
        monkeypatch: patches the slot count.
    """
    monkeypatch.setattr(chat_server, "MAX_CONCURRENT_CHATS", 1)
    messages = HeldMessages()
    with running(messages, user_is_token, limiter=slow_limiter(1)) as (server, _):
        first = threading.Thread(target=send, args=(server, as_shopper("a")))
        first.start()
        assert messages.held.started.wait(10)
        assert send(server, as_shopper("b"))[0] == 503
        messages.held.release.set()
        first.join(10)
        assert server.active_users == set()
        # "b" still has its token: the slot is free and the answer starts.
        messages.held.release.set()
        assert send(server, as_shopper("b"))[0] == 200


def test_the_busy_429_has_no_retry_after() -> None:
    """While a question streams, the answer is "one at a time", not a rate limit."""
    messages = HeldMessages()
    with running(messages, limiter=slow_limiter(5)) as (server, _):
        first = threading.Thread(target=send, args=(server,))
        first.start()
        assert messages.held.started.wait(10)
        status, _, headers = send(server)
        messages.held.release.set()
        first.join(10)
    assert status == 429
    assert "Retry-After" not in headers


def test_a_transient_failure_is_retried_and_the_browser_is_pinged() -> None:
    """One 503 from the model, then the answer; a ping goes out before the wait."""
    waits: list[float] = []
    failure = LLMError("x", 503)
    messages = FlakyMessages([failure], FakeMessages(response("ok")))
    with running(messages, retry=RetryPolicy(), retry_sleep=waits.append) as (server, _):
        status, body, _ = send(server)
    assert status == 200
    assert events(body)[-1] == DONE
    # The fake reply also makes the server write a ping for its thinking block, but only
    # after the stream opens. A ping before any event can come only from the retry.
    assert body.startswith(": ping")
    assert len(waits) == 1


def wait_until_released(server: ChatServer) -> None:
    """Wait for the handler thread to finish and give its claim back.

    Args:
        server: the running server.
    """
    deadline = time.monotonic() + 10
    while server.active_users and time.monotonic() < deadline:
        time.sleep(0.01)
    assert server.active_users == set()


def test_a_browser_that_leaves_during_the_wait_costs_no_second_call() -> None:
    """A plain close (FIN, no reset) during the sleep: a ping write would still succeed.

    The check before the next request looks at the socket instead, so the model is called
    once, not twice.
    """
    client_box: list[socket.socket] = []
    slept = threading.Event()

    def browser_leaves(seconds: float) -> None:
        """Close the browser's side while the server "sleeps", then let the close arrive.

        Args:
            seconds: ignored.
        """
        # Read what was sent (the status line, headers and the ping): a close with unread
        # data makes the OS send a reset, and a reset fails the next write. A clean close
        # is the case that only the socket check can see.
        received = b""
        while b": ping" not in received:
            chunk = client_box[0].recv(4096)
            assert chunk, "the server closed before sending the ping"
            received += chunk
        client_box[0].close()
        time.sleep(0.2)
        slept.set()

    messages = FlakyMessages([LLMError("x", 503)], FakeMessages(response("ok")))
    with running(messages, retry=RetryPolicy(), retry_sleep=browser_leaves) as (server, _):
        client = socket.create_connection(("127.0.0.1", server.server_port), timeout=10)
        client_box.append(client)
        client.sendall(raw_request())
        # Only after the retry wait began is the claim certainly taken and then given back.
        assert slept.wait(10)
        wait_until_released(server)
    assert messages.enter_calls == 1


def test_a_browser_that_stays_gets_the_retry() -> None:
    """The same script with the browser still connected: the second call is made."""
    messages = FlakyMessages([LLMError("x", 503)], FakeMessages(response("ok")))
    with running(messages, retry=RetryPolicy(), retry_sleep=lambda seconds: None) as (server, _):
        status, body, _ = send(server)
    assert (status, events(body)[-1]) == (200, DONE)
    assert messages.enter_calls == 2


@contextmanager
def tcp_pair() -> Iterator[tuple[socket.socket, socket.socket]]:
    """Connect two sockets over loopback TCP, as the browser and the server are.

    socket.socketpair() is not used: on Linux it is AF_UNIX, where a linger close is a plain
    end-of-file, so the reset path of peer_left would never run in CI.

    Yields:
        The server's end and the browser's end.
    """
    listener = socket.create_server(("127.0.0.1", 0))
    browser = socket.create_connection(listener.getsockname(), timeout=5)
    listener.settimeout(5)
    mine, _ = listener.accept()
    listener.close()
    try:
        yield mine, browser
    finally:
        mine.close()
        browser.close()


def test_peer_left_sees_what_a_write_cannot() -> None:
    """Open and silent is not gone; a pending byte is not consumed; a close is."""
    with tcp_pair() as (mine, theirs):
        assert peer_left(mine) is False
        theirs.sendall(b"x")
        # The byte may still be on its way, and the "not consumed" check below would pass
        # without proving anything. Wait for it.
        assert select.select([mine], [], [], 5)[0]
        assert peer_left(mine) is False
        mine.settimeout(5)
        assert mine.recv(1) == b"x"
        theirs.close()
        assert select.select([mine], [], [], 5)[0]
        assert peer_left(mine) is True
        assert peer_left(mine) is True


def test_peer_left_sees_a_reset() -> None:
    """A reset (linger 0 close) is gone too; recv raises there, and that is not a crash."""
    with tcp_pair() as (mine, theirs):
        # The struct is two shorts on Windows and two ints elsewhere.
        layout = "HH" if os.name == "nt" else "ii"
        theirs.setsockopt(socket.SOL_SOCKET, socket.SO_LINGER, struct.pack(layout, 1, 0))
        theirs.close()
        assert select.select([mine], [], [], 5)[0]
        assert peer_left(mine) is True


def test_peer_left_on_a_closed_socket() -> None:
    """Our own closed socket has descriptor -1 and raises; that counts as gone, not a crash."""
    with tcp_pair() as (mine, _):
        mine.close()
        assert peer_left(mine) is True


def test_peer_left_cannot_look_without_a_descriptor(monkeypatch: pytest.MonkeyPatch) -> None:
    """Out of descriptors, the selector cannot even open: that is not proof the browser left.

    Args:
        monkeypatch: replaces the selector class for this test.
    """

    def out_of_descriptors() -> None:
        """Fail as the OS does when no file descriptor is left.

        Raises:
            OSError: always.
        """
        raise OSError(24, "Too many open files")

    monkeypatch.setattr(chat_server.selectors, "DefaultSelector", out_of_descriptors)
    with tcp_pair() as (mine, _):
        assert peer_left(mine) is False


def test_a_permanent_failure_is_not_retried() -> None:
    """A 401 from the model is reported at once, with a fixed code."""
    waits: list[float] = []
    messages = FlakyMessages([LLMError("x", 401)], FakeMessages(response("ok")))
    with running(messages, retry=RetryPolicy(), retry_sleep=waits.append) as (server, _):
        _, body, _ = send(server)
    assert events(body)[-1] == {"type": "error", "code": "model_error"}
    assert waits == []
