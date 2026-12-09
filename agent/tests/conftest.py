"""Shared test setup."""

import pytest


@pytest.fixture(autouse=True)
def no_real_key(monkeypatch: pytest.MonkeyPatch) -> None:
    """Hide credentials and settings from the environment. No test may reach the API.

    Args:
        monkeypatch: pytest's environment patcher.
    """
    names = ("API_KEY", "AUTH_TOKEN", "PROFILE", "BASE_URL", "LOG")
    agent = ("AGENT_MODEL", "AGENT_EFFORT", "AGENT_FALLBACKS", "MARKETPLACE_API_URL")
    for name in (*(f"ANTHROPIC_{part}" for part in names), *agent):
        monkeypatch.delenv(name, raising=False)
