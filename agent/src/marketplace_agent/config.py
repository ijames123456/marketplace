"""Settings read from the environment."""

from collections.abc import Mapping
from dataclasses import dataclass

# The cheaper choice is AGENT_MODEL=claude-haiku-5-5.
DEFAULT_MODEL = "claude-opus-5-5"
EFFORT_LEVELS = ("low", "medium", "high", "xhigh", "max")
# Thinking cannot be turned off on the default model and counts toward this limit.
MAX_TOKENS = 16000
# The default of the Go server's -addr flag.
DEFAULT_API_URL = "http://localhost:8080"


@dataclass(frozen=True)
class Settings:
    """How to call the model.

    Attributes:
        model: Claude model ID.
        effort: how much the model may spend on thinking.
        use_fallbacks: let the API retry a refused request on another model.
    """

    model: str
    effort: str
    use_fallbacks: bool


def load_settings(env: Mapping[str, str]) -> Settings:
    """Build settings from environment variables.

    Args:
        env: the environment, usually os.environ.

    Returns:
        The settings, with defaults for empty or missing variables.

    Raises:
        ValueError: AGENT_EFFORT is not a known level.
    """
    effort = env.get("AGENT_EFFORT") or "medium"
    # Fail here: a typo would otherwise surface as a 400 from a billed API.
    if effort not in EFFORT_LEVELS:
        raise ValueError(f"AGENT_EFFORT must be one of {', '.join(EFFORT_LEVELS)}")
    model = env.get("AGENT_MODEL") or DEFAULT_MODEL
    # "default" fallbacks do nothing on Haiku, and the docs advise against sending them.
    wanted = env.get("AGENT_FALLBACKS") != "off"
    return Settings(
        model=model,
        effort=effort,
        use_fallbacks=wanted and not model.startswith("claude-haiku"),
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
