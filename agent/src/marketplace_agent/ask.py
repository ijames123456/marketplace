"""Command line: python -m marketplace_agent.ask "หาหูฟังไม่เกิน 2,000 บาท"."""

import logging
import os
import sys
from collections.abc import Callable
from typing import Any

import anthropic
import httpx2

from marketplace_agent.assistant import answer
from marketplace_agent.catalog_api import make_http_client
from marketplace_agent.cli import failure_message
from marketplace_agent.config import load_api_url, load_settings
from marketplace_agent.extract import ExtractionError

HttpFactory = Callable[[str], httpx2.Client]


def run(text: str, make_client: Callable[[], Any], make_http: HttpFactory) -> int:
    """Answer and print one question.

    Args:
        text: what the shopper typed.
        make_client: builds the Anthropic client.
        make_http: builds the marketplace API client from its URL.

    Returns:
        0 on success, 1 on an error.
    """
    try:
        settings = load_settings(os.environ)
        with make_http(load_api_url(os.environ)) as http:
            reply = answer(make_client().beta.messages, http, settings, text)
    except ValueError as error:
        print(error, file=sys.stderr)
        return 1
    except (ExtractionError, anthropic.AnthropicError, TypeError) as error:
        print(failure_message(error), file=sys.stderr)
        return 1
    print(reply)
    return 0


def main(
    argv: list[str] | None = None,
    make_client: Callable[[], Any] = anthropic.Anthropic,
    make_http: HttpFactory = make_http_client,
) -> int:
    """Entry point.

    Args:
        argv: arguments without the program name; defaults to sys.argv.
        make_client: builds the Anthropic client.
        make_http: builds the marketplace API client.

    Returns:
        The process exit code.
    """
    # Windows consoles may not default to UTF-8, and the messages are Thai.
    sys.stdout.reconfigure(encoding="utf-8")
    sys.stderr.reconfigure(encoding="utf-8")
    args = sys.argv[1:] if argv is None else argv
    if len(args) != 1:
        print('usage: python -m marketplace_agent.ask "<คำถาม>"', file=sys.stderr)
        return 1
    logging.basicConfig(level=logging.WARNING, format="%(message)s")
    logging.getLogger("marketplace_agent").setLevel(logging.INFO)
    return run(args[0], make_client, make_http)


if __name__ == "__main__":
    sys.exit(main())
