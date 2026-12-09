"""Shared test setup."""

import pytest


@pytest.fixture(autouse=True)
def no_real_key(monkeypatch: pytest.MonkeyPatch) -> None:
    """Hide real credentials so a test can never make a billed call.

    Args:
        monkeypatch: pytest's environment patcher.
    """
    for name in ("ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "AGENT_MODEL", "AGENT_EFFORT"):
        monkeypatch.delenv(name, raising=False)
