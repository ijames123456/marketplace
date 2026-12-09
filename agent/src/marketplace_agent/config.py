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
DEFAULT_AGENT_ADDR = "127.0.0.1:8090"
# The chat endpoint spends money and has no TLS, so it is never reachable from outside.
# These names are also the only Host values it accepts.
LOOPBACK_HOSTS = ("127.0.0.1", "localhost")
MAX_BODY_BYTES = 4096
MAX_CONCURRENT_CHATS = 2
# Per read, not for the whole answer: a stream that keeps talking is not cut.
MODEL_TIMEOUT = 60.0
MODEL_CONNECT_TIMEOUT = 5.0
# Retry.py does the retrying for every provider, so the SDK's own retry is off. Both on
# would multiply: 3 x 3 calls for one question.
MODEL_ATTEMPTS = 3
BACKOFF_BASE = 1.0
BACKOFF_CAP = 8.0
# A retry that would end after this many seconds is not started: the shopper is waiting,
# and the sleeping thread holds one of the few slots. Counted from the first model call
# of the question, across all its tool rounds.
RETRY_DEADLINE = 20.0
MAX_RETRY_AFTER = 20.0
# Gemini's free tier answers 429 with no Retry-After. Full jitter then waited 0.1-0.9 s and
# all 3 tries were spent in about a second, while its limit is counted in minutes. A rate
# limit with no hint waits this long plus the jitter. Worst case 6 s + 7 s fits in
# RETRY_DEADLINE when the calls are fast; a slow call or an earlier tool round can use it up.
RATE_LIMIT_FLOOR = 5.0
# Token bucket per shopper: a burst of 5 questions, then one more every minute.
RATE_BURST = 5
RATE_PER_SECOND = 1 / 60
RATE_MAX_USERS = 10_000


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
