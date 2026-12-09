"""Choose the model client from the environment."""

import os
from collections.abc import Mapping
from typing import Any

import anthropic
import httpx2

from marketplace_agent.config import PROVIDERS
from marketplace_agent.openai_compat import ChatClient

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
    return anthropic.Anthropic()
