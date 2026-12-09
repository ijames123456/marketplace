"""The only HTTP code in the agent: read-only GETs on the public marketplace API."""

import logging
from collections.abc import Mapping

import httpx2
from pydantic import BaseModel, ValidationError

DEFAULT_TIMEOUT = 5.0

# Its INFO line prints the whole URL, and q is text that came from the user.
logging.getLogger("httpx2").setLevel(logging.WARNING)


class ToolError(Exception):
    """A tool could not do its work. The message is fixed text, safe to give the model."""


class CatalogError(ToolError):
    """The catalog gave no usable answer. Never holds the URL or the body."""


class ApiProduct(BaseModel):
    """The product fields the agent reads.

    The description is left out on purpose: any user can write one, so it is the
    easiest place to plant instructions for the model, and it costs tokens.
    """

    id: str
    name: str
    price_satang: int
    in_stock: bool


class ApiPage(BaseModel):
    """One page of GET /products."""

    items: list[ApiProduct]
    next_cursor: str | None


def make_http_client(base_url: str) -> httpx2.Client:
    """Build the client for the marketplace API.

    Args:
        base_url: where the API runs. It comes from configuration, never from the model.

    Returns:
        A client with a timeout that does not follow redirects to other hosts.
    """
    return httpx2.Client(base_url=base_url, timeout=DEFAULT_TIMEOUT, follow_redirects=False)


def get_response(
    http: httpx2.Client, path: str, params: Mapping[str, str] | None = None
) -> httpx2.Response:
    """Send one GET.

    Args:
        http: the API client.
        path: a path built by this program.
        params: query parameters.

    Returns:
        The response, whatever its status.

    Raises:
        CatalogError: the API could not be reached in time.
    """
    try:
        return http.get(path, params=params)
    except httpx2.HTTPError:
        raise CatalogError("catalog unreachable") from None


def read_body[Body: BaseModel](response: httpx2.Response, shape: type[Body]) -> Body:
    """Check the status and the shape of an answer.

    Args:
        response: what the API sent.
        shape: the model the body must match.

    Returns:
        The parsed body.

    Raises:
        CatalogError: the status is not 200 or the body is wrong.
    """
    if response.status_code != 200:
        raise CatalogError(f"catalog answered {response.status_code}")
    try:
        return shape.model_validate_json(response.content)
    except ValidationError:
        raise CatalogError("catalog answer has the wrong shape") from None
