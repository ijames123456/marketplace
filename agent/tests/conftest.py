"""Shared test setup."""

import pytest


@pytest.fixture(autouse=True)
def no_real_key(monkeypatch: pytest.MonkeyPatch) -> None:
    """Hide credentials and settings from the environment. Tests only ever use fakes.

    Args:
        monkeypatch: pytest's environment patcher.
    """
    names = ("API_KEY", "AUTH_TOKEN", "PROFILE", "BASE_URL")
    agent = ("AGENT_MODEL", "AGENT_EFFORT", "AGENT_FALLBACKS")
    for name in (*(f"ANTHROPIC_{part}" for part in names), *agent):
        monkeypatch.delenv(name, raising=False)
