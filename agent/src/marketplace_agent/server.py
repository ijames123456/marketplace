"""The chat server: POST /chat streams one answer as Server-Sent Events.

Run: python -m marketplace_agent.server
The standard library server is enough for local development and shows every header.
It is not hardened for the internet, which is one reason it binds loopback only.
"""

import json
import logging
import os
import sys
import threading
import traceback
from collections.abc import Callable
from dataclasses import dataclass
from email.message import Message
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import IO, Any
from urllib.parse import urlsplit

import anthropic
import httpx2
from pydantic import BaseModel, ConfigDict, ValidationError

from marketplace_agent.assistant import answer
from marketplace_agent.catalog_api import make_http_client
from marketplace_agent.chat_events import (
    DONE,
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
    MODEL_CONNECT_TIMEOUT,
    MODEL_MAX_RETRIES,
    MODEL_TIMEOUT,
    Settings,
    load_agent_addr,
    load_api_url,
    load_settings,
)
from marketplace_agent.extract import MessagesAPI, check_input
from marketplace_agent.providers import make_client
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
    """

    messages: MessagesAPI
    tools_http: httpx2.Client
    auth_http: httpx2.Client
    settings: Settings


class ChatRequest(BaseModel):
    """The body of POST /chat."""

    model_config = ConfigDict(extra="forbid", strict=True)

    text: str


class Rejection(Exception):
    """A request refused before any billed call."""

    def __init__(self, status: int, detail: str) -> None:
        """Describe the refusal.

        Args:
            status: the HTTP status.
            detail: fixed text for the client.
        """
        super().__init__(detail)
        self.status = status
        self.detail = detail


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


def stream_chat(deps: ChatDeps, text: str, emit: EventSink) -> str:
    """Answer one question into the sink, ending with "done" or "error".

    Args:
        deps: the model and the API.
        text: the checked question.
        emit: the response sink.

    Returns:
        The outcome for the log.
    """
    try:
        answer(deps.messages, deps.tools_http, deps.settings, text, emit)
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
            Rejection: 429 when this shopper is already being answered, 503 when
                every slot is taken.
        """
        with self.lock:
            if user_id in self.active_users:
                raise Rejection(429, "one question at a time")
            if not self.slots.acquire(blocking=False):
                raise Rejection(503, "the assistant is busy")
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
            self.send_problem(rejection.status, rejection.detail)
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
        outcome = stream_chat(self.server.deps, text, make_sink(self.wfile))
        logger.info("chat outcome=%s", outcome)

    def start_stream(self) -> None:
        """Send the status line and headers of an event stream."""
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream; charset=utf-8")
        self.send_header("Cache-Control", "no-store")
        self.send_header("X-Content-Type-Options", "nosniff")
        self.end_headers()

    def send_problem(self, status: int, detail: str) -> None:
        """Answer with the same Problem format as the Go API.

        Args:
            status: the HTTP status.
            detail: fixed text.
        """
        title = self.responses[status][0]
        body = json.dumps({"title": title, "status": status, "detail": detail}).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/problem+json")
        self.send_header("Content-Length", str(len(body)))
        self.send_header("X-Content-Type-Options", "nosniff")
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


def make_anthropic_client() -> anthropic.Anthropic:
    """Build the model client with the retry and timeout choices spelled out.

    Returns:
        The client. The SDK reads the key from the environment.
    """
    return anthropic.Anthropic(
        max_retries=MODEL_MAX_RETRIES,
        timeout=httpx2.Timeout(MODEL_TIMEOUT, connect=MODEL_CONNECT_TIMEOUT),
    )


def make_model_client() -> Any:
    """Build the client for AGENT_PROVIDER.

    Returns:
        The Anthropic client with the choices above, or the adapter of a free provider.

    Raises:
        ValueError: the provider is unknown or its credentials are missing.
    """
    if (os.environ.get("AGENT_PROVIDER") or "anthropic") == "anthropic":
        return make_anthropic_client()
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
        deps = ChatDeps(model.beta.messages, tools_http, auth_http, settings)
        server = ChatServer(address, deps)
        logger.info("agent listening on %s:%d", *address)
        serve(server)
    return 0


if __name__ == "__main__":
    sys.exit(main())
