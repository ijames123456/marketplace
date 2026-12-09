"""Command line: python -m marketplace_agent.cli "หาหูฟังไม่เกิน 2,000 บาท"."""

import json
import logging
import os
import sys
from collections.abc import Callable
from dataclasses import asdict
from typing import Any

import anthropic

from marketplace_agent.config import load_settings
from marketplace_agent.extract import ExtractionError, extract_plan
from marketplace_agent.openai_compat import LLMError
from marketplace_agent.providers import make_retrying_client as make_default_client
from marketplace_agent.query import SearchPlan, to_query_params


def render(plan: SearchPlan) -> str:
    """Format a plan for the terminal.

    Args:
        plan: the validated search.

    Returns:
        JSON with the plan and the API queries; Thai stays readable.
    """
    body = {"plan": asdict(plan), "queries": to_query_params(plan)}
    return json.dumps(body, ensure_ascii=False, indent=2)


def failure_message(error: Exception) -> str:
    """Describe a failed call without quoting it.

    Args:
        error: what the call raised.

    Returns:
        A message that holds no request text.

    Raises:
        TypeError: the error is a bug in this program, not missing credentials.
    """
    if isinstance(error, LLMError):
        # Fixed text made by this program ("model API returned 404"): it holds no body.
        return f"request failed: {error}"
    if not isinstance(error, TypeError):
        # Only the class name: API error bodies can quote the request.
        return f"request failed: {type(error).__name__}"
    # The SDK raises TypeError("Could not resolve authentication method...") without credentials.
    if "authentication" not in str(error):
        raise error
    return "no Anthropic credentials found; set ANTHROPIC_API_KEY"


def setup_logging() -> None:
    """Show this program's cost lines and nothing that could quote the request."""
    logging.basicConfig(level=logging.WARNING, format="%(message)s")
    logging.getLogger("marketplace_agent").setLevel(logging.INFO)
    # ANTHROPIC_LOG makes the SDK log request bodies and URLs. It sets the levels when
    # anthropic is imported, so overriding them here, after the imports, wins.
    for name in ("anthropic", "httpx2"):
        logging.getLogger(name).setLevel(logging.WARNING)


def run(text: str, make_client: Callable[[], Any]) -> int:
    """Extract and print one search.

    Args:
        text: what the shopper typed.
        make_client: builds the model client.

    Returns:
        0 on success, 1 on an error, 2 when the text is not a product search.
    """
    try:
        settings = load_settings(os.environ)
        plan = extract_plan(make_client().beta.messages, settings, text)
    except ValueError as error:
        print(error, file=sys.stderr)
        return 1
    except (ExtractionError, anthropic.AnthropicError, TypeError) as error:
        print(failure_message(error), file=sys.stderr)
        return 1
    if plan is None:
        print("ไม่ใช่การค้นหาสินค้า")
        return 2
    print(render(plan))
    return 0


def main(
    argv: list[str] | None = None,
    make_client: Callable[[], Any] = make_default_client,
) -> int:
    """Entry point.

    Args:
        argv: arguments without the program name; defaults to sys.argv.
        make_client: builds the client for AGENT_PROVIDER. Keys come from the environment.

    Returns:
        The process exit code.
    """
    # Windows consoles may not default to UTF-8, and the messages are Thai.
    sys.stdout.reconfigure(encoding="utf-8")
    sys.stderr.reconfigure(encoding="utf-8")
    args = sys.argv[1:] if argv is None else argv
    if len(args) != 1:
        print('usage: python -m marketplace_agent.cli "<คำขอ>"', file=sys.stderr)
        return 1
    setup_logging()
    return run(args[0], make_client)


if __name__ == "__main__":
    sys.exit(main())
