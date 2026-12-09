"""Settings read from the environment."""

from collections.abc import Mapping
from dataclasses import dataclass

# The cheaper choice is AGENT_MODEL=claude-haiku-5-5.
DEFAULT_MODEL = "claude-opus-5-5"
# "ollama" and "gemini" are the free ways to run the agent; "anthropic" is the default.
PROVIDERS = ("anthropic", "ollama", "gemini")
# Models that can call tools. Override with AGENT_MODEL.
DEFAULT_MODELS = {
    "anthropic": DEFAULT_MODEL,
    "ollama": "qwen3:8b",
    # gemini-2.5-flash answers 404 for new keys; Google names this one as its replacement.
    "gemini": "gemini-3.5-flash-lite",
}
EFFORT_LEVELS = ("low", "medium", "high", "xhigh", "max")
# Thinking cannot be turned off on the default model and counts toward this limit.
MAX_TOKENS = 16000
# The default of the Go server's -addr flag.
DEFAULT_API_URL = "http://localhost:8080"


@dataclass(frozen=True)
class Settings:
    """How to call the model.

    Attributes:
        model: model ID for the provider.
        effort: how much the model may spend on thinking.
        use_fallbacks: let the API retry a refused request on another model.
        provider: who runs the model: one of PROVIDERS.
    """

    model: str
    effort: str
    use_fallbacks: bool
    provider: str = "anthropic"


def load_settings(env: Mapping[str, str]) -> Settings:
    """Build settings from environment variables.

    Args:
        env: the environment, usually os.environ.

    Returns:
        The settings, with defaults for empty or missing variables.

    Raises:
        ValueError: AGENT_EFFORT or AGENT_PROVIDER is not a known value.
    """
    effort = env.get("AGENT_EFFORT") or "medium"
    # Fail here: a typo would otherwise surface as a 400 from a billed API.
    if effort not in EFFORT_LEVELS:
        raise ValueError(f"AGENT_EFFORT must be one of {', '.join(EFFORT_LEVELS)}")
    provider = env.get("AGENT_PROVIDER") or "anthropic"
    if provider not in PROVIDERS:
        raise ValueError(f"AGENT_PROVIDER must be one of {', '.join(PROVIDERS)}")
    model = env.get("AGENT_MODEL") or DEFAULT_MODELS[provider]
    # "default" fallbacks do nothing on Haiku, and the docs advise against sending them.
    # Only Anthropic has server-side fallbacks at all.
    wanted = provider == "anthropic" and env.get("AGENT_FALLBACKS") != "off"
    return Settings(
        model=model,
        effort=effort,
        use_fallbacks=wanted and not model.startswith("claude-haiku"),
        provider=provider,
    )


def load_api_url(env: Mapping[str, str]) -> str:
    """Find the marketplace API.

    Args:
        env: the environment, usually os.environ.

    Returns:
        The base URL without a trailing slash.

    Raises:
        ValueError: MARKETPLACE_API_URL is not an http or https URL.
    """
    url = env.get("MARKETPLACE_API_URL") or DEFAULT_API_URL
    if not url.startswith(("http://", "https://")):
        raise ValueError("MARKETPLACE_API_URL must start with http:// or https://")
    return url.rstrip("/")
