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
DEFAULT_AGENT_ADDR = "127.0.0.1:8090"
# The chat endpoint spends money and has no TLS, so it is never reachable from outside.
# These names are also the only Host values it accepts.
LOOPBACK_HOSTS = ("127.0.0.1", "localhost")
MAX_BODY_BYTES = 4096
MAX_CONCURRENT_CHATS = 2
# Per read, not for the whole answer: a stream that keeps talking is not cut.
MODEL_TIMEOUT = 60.0
MODEL_CONNECT_TIMEOUT = 5.0
# The SDK retries 408, 409, 429, 5xx and connection errors, only before the stream starts.
MODEL_MAX_RETRIES = 2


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


def load_agent_addr(env: Mapping[str, str]) -> tuple[str, int]:
    """Find where the chat server listens.

    Args:
        env: the environment, usually os.environ.

    Returns:
        Host and port.

    Raises:
        ValueError: AGENT_ADDR is not a loopback host with a port from 1 to 65535.
    """
    host, _, port = (env.get("AGENT_ADDR") or DEFAULT_AGENT_ADDR).rpartition(":")
    # isdecimal, not isdigit: isdigit accepts characters (such as superscripts) that int() rejects.
    if host not in LOOPBACK_HOSTS or not port.isdecimal() or not 0 < int(port) < 65536:
        raise ValueError("AGENT_ADDR must be 127.0.0.1:<port> or localhost:<port>")
    return host, int(port)
