"""Who is asking: the chat server checks the shopper's session with the Go API."""

import re

import httpx2
from pydantic import BaseModel, ValidationError

SESSION_COOKIE = "__Host-session"
# An allow-list: the value is copied into a request header.
_TOKEN = re.compile(r"[A-Za-z0-9_-]{1,128}")


class SessionCheckError(Exception):
    """The API could not say whether the session is valid."""


class ApiUser(BaseModel):
    """The field of GET /me that proves the answer is a user."""

    id: str


def session_token(cookie_header: str | None) -> str | None:
    """Pick the session cookie out of a Cookie header.

    Not http.cookies.SimpleCookie: one cookie it cannot parse (any other app on
    localhost can set one) makes it silently drop every cookie after it.

    Args:
        cookie_header: the raw header, or None.

    Returns:
        The token, or None when there is none or it has unexpected characters.
    """
    for pair in (cookie_header or "").split(";"):
        name, _, value = pair.strip().partition("=")
        if name == SESSION_COOKIE:
            return value if _TOKEN.fullmatch(value) else None
    return None


def check_session(auth_http: httpx2.Client, token: str) -> str | None:
    """Ask the API who owns the token.

    Args:
        auth_http: a client used for nothing else. An HTTP client remembers
            Set-Cookie, and a shared one could send one shopper's cookie for another.
        token: from session_token.

    Returns:
        The user ID, or None when the session is not valid.

    Raises:
        SessionCheckError: the API did not give a usable answer.
    """
    try:
        response = auth_http.get("/me", headers={"Cookie": f"{SESSION_COOKIE}={token}"})
    except httpx2.HTTPError:
        raise SessionCheckError("API unreachable") from None
    finally:
        auth_http.cookies.clear()
    if response.status_code == 401:
        return None
    if response.status_code != 200:
        raise SessionCheckError(f"API answered {response.status_code}")
    try:
        return ApiUser.model_validate_json(response.content).id
    except ValidationError:
        raise SessionCheckError("API answer has the wrong shape") from None
