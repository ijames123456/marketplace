"""What the chat server sends to the browser: the events and their wire format."""

import json
from collections.abc import Callable
from typing import Any

import anthropic
import httpx2

from marketplace_agent.extract import (
    ExtractionError,
    LoopLimitError,
    RefusedError,
    TruncatedError,
)
from marketplace_agent.openai_compat import LLMError
from marketplace_agent.tools import TOOLS

Event = dict[str, Any]
EventSink = Callable[[Event], None]

DONE: Event = {"type": "done"}
# Throw away the text shown so far.
RESET: Event = {"type": "reset"}
# Carries nothing. It exists so that writing it fails when the browser has left.
PING: Event = {"type": "ping"}

# Order matters: the first class that matches wins.
_ERROR_CODES: tuple[tuple[type[Exception], str], ...] = (
    (RefusedError, "refused"),
    (TruncatedError, "truncated"),
    (LoopLimitError, "loop_limit"),
    # Before ExtractionError, which it extends: a 429 is not a bad answer.
    (LLMError, "model_error"),
    (ExtractionError, "bad_answer"),
    (anthropic.AnthropicError, "model_error"),
    # The SDK does not wrap network errors that happen while a stream is being read.
    (httpx2.HTTPError, "model_error"),
)


class ClientGone(Exception):
    """The browser stopped reading."""


def text_event(text: str) -> Event:
    """Build a piece of the answer.

    Args:
        text: the new characters.

    Returns:
        The event.
    """
    return {"type": "text", "text": text}


def tool_event(name: str, ok: bool) -> Event:
    """Report a finished tool call.

    Args:
        name: what the model asked for; made-up names are not passed on.
        ok: whether it worked.

    Returns:
        The event.
    """
    return {"type": "tool", "name": name if name in TOOLS else "unknown", "ok": ok}


def error_event(code: str) -> Event:
    """Report that there will be no complete answer.

    Args:
        code: one of the codes of error_code.

    Returns:
        The event.
    """
    return {"type": "error", "code": code}


def error_code(error: Exception) -> str:
    """Choose what the browser is told. Never the exception text: it can quote the request.

    Args:
        error: what answering raised.

    Returns:
        A fixed code; "internal" means a bug in this program.
    """
    for kind, code in _ERROR_CODES:
        if isinstance(error, kind):
            return code
    # The SDK raises TypeError("Could not resolve authentication method...") without credentials.
    if isinstance(error, TypeError) and "authentication" in str(error):
        return "not_configured"
    return "internal"


def encode(event: Event) -> bytes:
    """Format one Server-Sent Events frame.

    Args:
        event: what to send.

    Returns:
        A comment line for PING, otherwise one "data:" line. JSON escapes newlines,
        so the text cannot end the frame early.
    """
    if event == PING:
        return b": ping\n\n"
    return f"data: {json.dumps(event, ensure_ascii=False)}\n\n".encode()
