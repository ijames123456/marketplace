"""Shared test setup."""

import logging
from collections.abc import Iterator

import pytest


@pytest.fixture(autouse=True)
def restore_log_levels() -> Iterator[None]:
    """Undo the logger levels that a command under test changes.

    Yields:
        Nothing; the levels are restored after the test.
    """
    loggers = [logging.getLogger(name) for name in ("marketplace_agent", "anthropic", "httpx2")]
    levels = [logger.level for logger in loggers]
    yield
    for logger, level in zip(loggers, levels, strict=True):
        logger.setLevel(level)


@pytest.fixture(autouse=True)
def no_real_key(monkeypatch: pytest.MonkeyPatch) -> None:
    """Hide credentials and settings from the environment. No test may reach the API.

    Args:
        monkeypatch: pytest's environment patcher.
    """
    names = ("API_KEY", "AUTH_TOKEN", "PROFILE", "BASE_URL", "LOG")
    agent = (
        "AGENT_MODEL",
        "AGENT_EFFORT",
        "AGENT_FALLBACKS",
        "AGENT_PROVIDER",
        "GEMINI_API_KEY",
        "OLLAMA_BASE_URL",
        "MARKETPLACE_API_URL",
        "AGENT_ADDR",
    )
    for name in (*(f"ANTHROPIC_{part}" for part in names), *agent):
        monkeypatch.delenv(name, raising=False)
