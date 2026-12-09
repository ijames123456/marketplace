"""Choose the model client from the environment."""

import os
from collections.abc import Mapping
from types import SimpleNamespace
from typing import Any

import anthropic
import httpx2

from marketplace_agent.config import MODEL_CONNECT_TIMEOUT, MODEL_TIMEOUT, PROVIDERS
from marketplace_agent.openai_compat import ChatClient
from marketplace_agent.retry import RetryingMessages, RetryPolicy

OLLAMA_URL = "http://localhost:11434/v1"
GEMINI_URL = "https://generativelanguage.googleapis.com/v1beta/openai"


def _is_http_url(url: str) -> bool:
    """Check a configured URL before it is used.

    Args:
        url: the value from the environment.

    Returns:
        True for an http or https URL that parses and names a host.
    """
    try:
        parsed = httpx2.URL(url)
    except httpx2.InvalidURL:
        return False
    return parsed.scheme in ("http", "https") and bool(parsed.host)


def ollama_client(env: Mapping[str, str]) -> ChatClient:
    """Build a client for a local Ollama server.

    Args:
        env: the environment.

    Returns:
        A client. OLLAMA_BASE_URL overrides the default address.

    Raises:
        ValueError: OLLAMA_BASE_URL is not an http or https URL.
    """
    url = env.get("OLLAMA_BASE_URL") or OLLAMA_URL
    if not _is_http_url(url):
        raise ValueError("OLLAMA_BASE_URL must be an http:// or https:// URL with a host")
    # Ollama needs no key but the header must not be empty. Its OpenAI endpoint ignores
    # tool_choice "none", so the client leaves the tools out on the last turn instead.
    return ChatClient(url, "ollama", honors_tool_choice=False)


def gemini_client(env: Mapping[str, str]) -> ChatClient:
    """Build a client for the Gemini API (free tier).

    Args:
        env: the environment.

    Returns:
        A client that sends GEMINI_API_KEY.

    Raises:
        ValueError: GEMINI_API_KEY is not set.
    """
    key = env.get("GEMINI_API_KEY")
    if not key:
        # A fixed message: the CLI prints ValueError text as it is.
        raise ValueError("no Gemini credentials found; set GEMINI_API_KEY")
    return ChatClient(GEMINI_URL, key)


def anthropic_client() -> anthropic.Anthropic:
    """Build the Anthropic client with the timeout and retry choices spelled out.

    Returns:
        The client. The SDK reads the key from the environment. Its own retry is off
        (max_retries=0): retry.py retries every provider the same way, and two layers
        would multiply the calls.
    """
    return anthropic.Anthropic(
        max_retries=0,
        timeout=httpx2.Timeout(MODEL_TIMEOUT, connect=MODEL_CONNECT_TIMEOUT),
    )


def make_client(env: Mapping[str, str] | None = None) -> Any:
    """Build the client for AGENT_PROVIDER.

    Args:
        env: the environment; defaults to os.environ.

    Returns:
        An object with `beta.messages.create`: the Anthropic SDK or a ChatClient.
        The provider is checked again here because tests and callers may skip load_settings.

    Raises:
        ValueError: the provider is unknown, or its credentials are missing.
    """
    env = os.environ if env is None else env
    provider = env.get("AGENT_PROVIDER") or "anthropic"
    if provider == "ollama":
        return ollama_client(env)
    if provider == "gemini":
        return gemini_client(env)
    if provider != "anthropic":
        raise ValueError(f"AGENT_PROVIDER must be one of {', '.join(PROVIDERS)}")
    return anthropic_client()


def make_retrying_client(env: Mapping[str, str] | None = None) -> Any:
    """Build the client for AGENT_PROVIDER, with retries on its calls.

    Args:
        env: the environment; defaults to os.environ.

    Returns:
        An object with `beta.messages`, the same shape make_client returns, whose
        messages retry transient failures. For the command line tools, which answer one
        question per process: the retry deadline never resets, so do not reuse this client
        for a second question. The server wraps each request itself so it can tell the
        browser it is waiting.

    Raises:
        ValueError: the provider is unknown, or its credentials are missing.
    """
    client = make_client(env)
    messages = RetryingMessages(client.beta.messages, RetryPolicy())
    return SimpleNamespace(beta=SimpleNamespace(messages=messages))
