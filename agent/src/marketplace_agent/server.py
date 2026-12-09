"""The chat server: POST /chat streams one answer as Server-Sent Events.

Run: python -m marketplace_agent.server
The standard library server is enough for local development and shows every header.
It is not hardened for the internet, which is one reason it binds loopback only.
"""

import json
import logging
import math
import os
import selectors
import socket
import sys
import threading
import time
import traceback
from collections.abc import Callable
from dataclasses import dataclass
from email.message import Message
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import IO, Any
from urllib.parse import urlsplit

import httpx2
from pydantic import BaseModel, ConfigDict, ValidationError

from marketplace_agent.assistant import answer
from marketplace_agent.catalog_api import make_http_client
from marketplace_agent.chat_events import (
    DONE,
    PING,
    ClientGone,
    Event,
    EventSink,
    encode,
    error_code,
    error_event,
)
from marketplace_agent.cli import setup_logging
from marketplace_agent.config import (
    LOOPBACK_HOSTS,
    MAX_BODY_BYTES,
    MAX_CONCURRENT_CHATS,
    RATE_BURST,
    RATE_MAX_USERS,
    RATE_PER_SECOND,
    Settings,
    load_agent_addr,
    load_api_url,
    load_settings,
)
from marketplace_agent.extract import MessagesAPI, check_input
from marketplace_agent.providers import make_client
from marketplace_agent.ratelimit import TokenBucketLimiter
from marketplace_agent.retry import RetryingMessages, RetryPolicy
from marketplace_agent.session import SessionCheckError, check_session, session_token

logger = logging.getLogger(__name__)


@dataclass(frozen=True)
class ChatDeps:
    """What a request needs, passed in so tests can use fakes.

    Attributes:
        messages: client.beta.messages.
        tools_http: the API client of the tools.
        auth_http: the API client of the session check, kept apart from tools_http.
        settings: how to call the model.
        retry: how to retry a failed model call; None means no retry (tests).
        limiter: the per-shopper rate limit; None means no limit (tests).
        retry_sleep: waits between tries; tests pass one that does not sleep.
    """

    messages: MessagesAPI
    tools_http: httpx2.Client
    auth_http: httpx2.Client
    settings: Settings
    retry: RetryPolicy | None = None
    limiter: TokenBucketLimiter | None = None
    retry_sleep: Callable[[float], None] = time.sleep


class ChatRequest(BaseModel):
    """The body of POST /chat."""

    model_config = ConfigDict(extra="forbid", strict=True)

    text: str


class Rejection(Exception):
    """A request refused before any billed call."""

    def __init__(self, status: int, detail: str, retry_after: float | None = None) -> None:
        """Describe the refusal.

        Args:
            status: the HTTP status.
            detail: fixed text for the client.
            retry_after: seconds until asking again may work, sent as Retry-After.
        """
        super().__init__(detail)
        self.status = status
        self.detail = detail
        # Whole seconds, rounded up: the header has no fractions, and early is wrong again.
        self.retry_after = None if retry_after is None else max(1, math.ceil(retry_after))


def host_name(netloc: str) -> str | None:
    """Take the host out of "host:port".

    Args:
        netloc: a Host header value.

    Returns:
        The host name, or None when it cannot be parsed.
    """
    try:
        return urlsplit(f"//{netloc}").hostname
    except ValueError:
        return None


def is_cross_origin(headers: Message) -> bool:
    """Decide like Go's http.CrossOriginProtection.

    Args:
        headers: of the request.

    Returns:
        True when a browser says another site sent this. Non-browsers send neither header.
    """
    site = headers.get("Sec-Fetch-Site")
    if site is not None:
        return site not in ("same-origin", "none")
    origin = headers.get("Origin")
    return origin is not None and urlsplit(origin).netloc != headers.get("Host")


def check_origin(headers: Message) -> None:
    """Refuse requests that another web site made the browser send.

    Args:
        headers: of the request.

    Raises:
        Rejection: 403.
    """
    # DNS rebinding: a hostile name pointed at 127.0.0.1 looks same-origin to the
    # browser, but the Host header still carries that name.
    if host_name(headers.get("Host", "")) not in LOOPBACK_HOSTS:
        raise Rejection(403, "unknown host")
    if is_cross_origin(headers):
        raise Rejection(403, "cross-origin request")


def body_length(headers: Message) -> int:
    """Check the headers that describe the body.

    Args:
        headers: of the request.

    Returns:
        The number of bytes to read.

    Raises:
        Rejection: 415, 411 or 413.
    """
    # A form on another site cannot send this type without a preflight.
    if headers.get_content_type() != "application/json":
        raise Rejection(415, "Content-Type must be application/json")
    length = headers.get("Content-Length", "")
    if not length.isdecimal():
        raise Rejection(411, "Content-Length is required")
    # Count digits first: int() on a very long string is slow, and Python caps it.
    if len(length) > len(str(MAX_BODY_BYTES)) or int(length) > MAX_BODY_BYTES:
        raise Rejection(413, "request body too large")
    return int(length)


def read_text(headers: Message, rfile: IO[bytes]) -> str:
    """Read and check the question.

    Args:
        headers: of the request.
        rfile: where the body comes from.

    Returns:
        The trimmed question.

    Raises:
        Rejection: the body is not acceptable.
        ClientGone: the connection broke while the body was being read.
    """
    length = body_length(headers)
    try:
        raw = rfile.read(length)
    except OSError:
        # Timeout or reset while the client was sending: nobody is left to answer.
        raise ClientGone from None
    try:
        return check_input(ChatRequest.model_validate_json(raw).text)
    except (ValidationError, ValueError):
        raise Rejection(400, 'body must be {"text": 1-500 characters}') from None


def check_user(deps: ChatDeps, cookie_header: str | None) -> str:
    """Require a logged-in shopper.

    Args:
        deps: holds the session check client.
        cookie_header: the raw Cookie header.

    Returns:
        The user ID.

    Raises:
        Rejection: 401 without a valid session, 503 when it cannot be checked.
    """
    token = session_token(cookie_header)
    if token is None:
        raise Rejection(401, "log in first")
    try:
        user_id = check_session(deps.auth_http, token)
    except SessionCheckError:
        raise Rejection(503, "cannot check the session") from None
    if user_id is None:
        raise Rejection(401, "log in first")
    return user_id


def make_sink(wfile: IO[bytes]) -> EventSink:
    """Build the function that writes events to one response.

    Args:
        wfile: the response body.

    Returns:
        The sink. It raises ClientGone when the write fails.
    """

    def emit(event: Event) -> None:
        """Send one event now.

        Args:
            event: what to send.

        Raises:
            ClientGone: the browser closed the connection or stopped reading.
        """
        try:
            wfile.write(encode(event))
            wfile.flush()
        except OSError:
            # Reset, broken pipe and write timeout alike: nobody is reading.
            raise ClientGone from None

    return emit


def log_bug(error: Exception) -> None:
    """Say where a bug happened without the message, which can quote user text.

    Args:
        error: an unexpected exception.
    """
    frame = traceback.extract_tb(error.__traceback__)[-1]
    logger.error("bug=%s at=%s:%s", type(error).__name__, frame.filename, frame.lineno)


def report_failure(error: Exception, emit: EventSink) -> str:
    """Tell the browser that the answer failed.

    Args:
        error: what answering raised.
        emit: the response sink.

    Returns:
        The outcome for the log.
    """
    code = error_code(error)
    if code == "internal":
        log_bug(error)
    try:
        emit(error_event(code))
    except ClientGone:
        return "client_gone"
    return code


def peer_left(sock: socket.socket) -> bool:
    """Tell whether the browser has closed its end, without writing anything.

    A write after the peer closed usually still succeeds (the bytes go into the kernel
    buffer and the reset comes back later), so a failed ping is noticed one write late,
    after the next paid request. Looking at the receive side shows the close at once.

    The question was read in full before the stream began and a browser sends nothing
    more while it waits, so a readable socket means end-of-file or a reset.

    Assumptions, both true today: the connection is plain TCP (an SSLSocket refuses
    `recv` with flags, so this would report "gone" for every client), and the client does
    not close only its sending side after the request (an HTTP/1.0 tool that did would be
    read as gone and lose its retries). Browsers and the Vite proxy do neither.

    Args:
        sock: the connection of the request.

    Returns:
        True when the peer closed or reset the connection.
    """
    try:
        # selectors, not select.select: select cannot take a descriptor number of 1024 or
        # more on Linux, and a server with many open connections could reach it.
        selector = selectors.DefaultSelector()
    except OSError:
        # Out of file descriptors: we cannot look, which is not the same as "gone". A
        # browser that is still there must not lose its retries because the server is busy.
        return False
    with selector:
        return _read_shows_close(selector, sock)


def _read_shows_close(selector: selectors.BaseSelector, sock: socket.socket) -> bool:
    """Look at the receive side of a socket.

    Args:
        selector: an open selector to use for the look.
        sock: the connection of the request.

    Returns:
        True when the socket shows end-of-file or a reset, or is already closed.
    """
    try:
        selector.register(sock, selectors.EVENT_READ)
        if not selector.select(timeout=0):
            return False
        # PEEK leaves any byte in place; b"" is end-of-file.
        return sock.recv(1, socket.MSG_PEEK) == b""
    except (OSError, ValueError):
        # A reset raises OSError. A socket that is already closed has descriptor -1 and
        # raises ValueError (measured on Windows; the same elsewhere). Nobody is there.
        return True


def never_gone() -> bool:
    """Stand in for a peer check when there is no socket to look at.

    Returns:
        False.
    """
    return False


def ping_notice(emit: EventSink, gone: Callable[[], bool]) -> Callable[[float], None]:
    """Build the function that runs before a retry waits and again after it.

    Args:
        emit: the response sink.
        gone: tells whether the browser has left.

    Returns:
        A function that checks the browser and writes a ping. It raises ClientGone when
        the browser has left, so a retry is not paid for in vain.
    """

    def notify(delay: float) -> None:
        """Check the browser, then write one ping.

        Args:
            delay: seconds of the coming wait; not sent.

        Raises:
            ClientGone: the browser closed the connection.
        """
        if gone():
            raise ClientGone
        emit(PING)

    return notify


def with_retry(deps: ChatDeps, emit: EventSink, gone: Callable[[], bool]) -> MessagesAPI:
    """Give one request its own retrying client.

    Args:
        deps: holds the model client and the policy.
        emit: the response sink.
        gone: tells whether the browser has left.

    Returns:
        The model client, wrapped when a policy is set.
    """
    if deps.retry is None:
        return deps.messages
    return RetryingMessages(
        deps.messages, deps.retry, sleep=deps.retry_sleep, on_retry=ping_notice(emit, gone)
    )


def stream_chat(
    deps: ChatDeps, text: str, emit: EventSink, gone: Callable[[], bool] = never_gone
) -> str:
    """Answer one question into the sink, ending with "done" or "error".

    Args:
        deps: the model and the API.
        text: the checked question.
        emit: the response sink.
        gone: tells whether the browser has left; checked around every retry wait.

    Returns:
        The outcome for the log.
    """
    try:
        answer(with_retry(deps, emit, gone), deps.tools_http, deps.settings, text, emit)
        emit(DONE)
    except ClientGone:
        return "client_gone"
    except Exception as error:
        # The status line is already sent, so every failure must become an event.
        return report_failure(error, emit)
    return "ok"


class ChatServer(ThreadingHTTPServer):
    """One thread per request, with a cap on how many may call the model."""

    daemon_threads = True
    # On Windows, SO_REUSEADDR lets another local process bind the same port and
    # share it, which could steal the session cookies sent to this server.
    allow_reuse_address = False

    def __init__(self, address: tuple[str, int], deps: ChatDeps) -> None:
        """Bind the socket.

        Args:
            address: host and port.
            deps: what requests use.
        """
        super().__init__(address, ChatHandler)
        self.deps = deps
        self.slots = threading.BoundedSemaphore(MAX_CONCURRENT_CHATS)
        # Who is being answered now. The lock makes "check, then add" one step.
        self.lock = threading.Lock()
        self.active_users: set[str] = set()

    def claim(self, user_id: str) -> None:
        """Reserve one answer for a shopper.

        Args:
            user_id: from the session check.

        Raises:
            Rejection: 429 when this shopper is already being answered, 429 with
                Retry-After when they asked too often, 503 when every slot is taken.
        """
        # One lock for all checks, always taken before the limiter's own lock. A refused
        # request (503) spends no token, because the token is taken last.
        with self.lock:
            if user_id in self.active_users:
                raise Rejection(429, "one question at a time")
            limiter = self.deps.limiter
            wait = limiter.wait_time(user_id) if limiter else 0.0
            if wait > 0:
                raise Rejection(429, "too many questions, wait a little", wait)
            if not self.slots.acquire(blocking=False):
                raise Rejection(503, "the assistant is busy")
            if limiter:
                limiter.take(user_id)
            self.active_users.add(user_id)

    def release(self, user_id: str) -> None:
        """Give the reservation back. Call it once for each successful claim.

        Args:
            user_id: the shopper that was passed to claim.
        """
        with self.lock:
            self.active_users.discard(user_id)
            self.slots.release()


class ChatHandler(BaseHTTPRequestHandler):
    """Handles one connection. HTTP/1.0, so the stream ends when the connection closes."""

    server: ChatServer
    # The default tells every client the Python version.
    server_version = "agent"
    sys_version = ""
    # Seconds a read or write may block, so a stuck client cannot hold a thread forever.
    timeout = 15

    def do_POST(self) -> None:
        """Handle POST /chat."""
        try:
            text, user_id = self.admit()
            self.server.claim(user_id)
        except Rejection as rejection:
            self.send_problem(rejection.status, rejection.detail, rejection.retry_after)
            return
        except ClientGone:
            logger.info("chat outcome=client_gone")
            return
        self.run_chat(text, user_id)

    def do_GET(self) -> None:
        """Only POST is offered."""
        self.send_problem(405, "use POST")

    def admit(self) -> tuple[str, str]:
        """Run every check that costs nothing, cheapest first.

        Returns:
            The question and the ID of the shopper who asked it.

        Raises:
            Rejection: the first check that failed.
            ClientGone: the client closed the connection while the body was read.
        """
        if self.path != "/chat":
            raise Rejection(404, "not found")
        check_origin(self.headers)
        text = read_text(self.headers, self.rfile)
        return text, check_user(self.server.deps, self.headers.get("Cookie"))

    def run_chat(self, text: str, user_id: str) -> None:
        """Stream the answer. The caller holds a claim, which this gives back.

        Args:
            text: the checked question.
            user_id: the shopper who holds the claim.
        """
        try:
            self.stream_and_log(text)
        finally:
            self.server.release(user_id)

    def stream_and_log(self, text: str) -> None:
        """Send the headers and the answer, then log the outcome.

        Args:
            text: the checked question.
        """
        try:
            self.start_stream()
        except OSError:
            # The browser left before the first byte: no model call is made.
            logger.info("chat outcome=client_gone")
            return
        outcome = stream_chat(
            self.server.deps, text, make_sink(self.wfile), lambda: peer_left(self.connection)
        )
        logger.info("chat outcome=%s", outcome)

    def start_stream(self) -> None:
        """Send the status line and headers of an event stream."""
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream; charset=utf-8")
        self.send_header("Cache-Control", "no-store")
        self.send_header("X-Content-Type-Options", "nosniff")
        self.end_headers()

    def send_problem(self, status: int, detail: str, retry_after: int | None = None) -> None:
        """Answer with the same Problem format as the Go API.

        Args:
            status: the HTTP status.
            detail: fixed text.
            retry_after: whole seconds for the Retry-After header, if the client can retry.
        """
        title = self.responses[status][0]
        body = json.dumps({"title": title, "status": status, "detail": detail}).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/problem+json")
        self.send_header("Content-Length", str(len(body)))
        self.send_header("X-Content-Type-Options", "nosniff")
        if retry_after is not None:
            self.send_header("Retry-After", str(retry_after))
        self.end_headers()
        self.wfile.write(body)

    def log_request(self, code: int | str = "-", size: int | str = "-") -> None:
        """Log the status only. The default logs the request line, which the client chose.

        Args:
            code: the response status.
            size: ignored.
        """
        # %s, not %d: the base class may pass a string such as "-".
        logger.info("http status=%s", code)

    def log_message(self, format: str, *args: Any) -> None:
        """Drop the other messages of the base class: they quote bad input.

        Args:
            format: ignored.
            *args: ignored.
        """


def make_model_client() -> Any:
    """Build the client for AGENT_PROVIDER.

    Returns:
        The client, without retries: the server wraps each request itself.

    Raises:
        ValueError: the provider is unknown or its credentials are missing.
    """
    return make_client(os.environ)


def serve(server: ChatServer) -> None:
    """Run until Ctrl+C.

    Args:
        server: bound and ready.
    """
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        logger.info("stopping")
    finally:
        server.server_close()


def main(make_model: Callable[[], Any] = make_model_client) -> int:
    """Entry point.

    Args:
        make_model: builds the model client for AGENT_PROVIDER.

    Returns:
        The process exit code.
    """
    setup_logging()
    try:
        settings = load_settings(os.environ)
        api_url = load_api_url(os.environ)
        address = load_agent_addr(os.environ)
        model = make_model()
    except ValueError as error:
        print(error, file=sys.stderr)
        return 1
    with make_http_client(api_url) as tools_http, make_http_client(api_url) as auth_http:
        limiter = TokenBucketLimiter(RATE_BURST, RATE_PER_SECOND, RATE_MAX_USERS)
        deps = ChatDeps(
            model.beta.messages,
            tools_http,
            auth_http,
            settings,
            retry=RetryPolicy(),
            limiter=limiter,
        )
        server = ChatServer(address, deps)
        logger.info("agent listening on %s:%d", *address)
        serve(server)
    return 0


if __name__ == "__main__":
    sys.exit(main())
