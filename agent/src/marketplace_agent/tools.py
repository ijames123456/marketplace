"""The tools the model may ask for: their definitions, input checks and execution."""

import json
import logging
import re
from collections.abc import Callable
from typing import Any

import httpx2
from pydantic import BaseModel, ConfigDict, ValidationError

from marketplace_agent.catalog_api import (
    ApiPage,
    ApiProduct,
    CatalogError,
    ToolError,
    get_response,
    read_body,
)
from marketplace_agent.money import satang_to_baht
from marketplace_agent.query import MAX_TERM_CHARS, PlanError, nullable_string, price_bounds

logger = logging.getLogger(__name__)

MAX_RESULTS = 10
# An allow-list: an ID goes into the URL path, so "../cart" or "p1?x=" must not pass.
_PRODUCT_ID = re.compile(r"[A-Za-z0-9_-]{1,64}")


class ToolInputError(ToolError):
    """The model sent input that breaks a rule."""


SEARCH_TOOL: dict[str, Any] = {
    "name": "search_products",
    "description": (
        "Search the marketplace catalog (read-only). One keyword per call. Product names are "
        "mostly English: call once with the English word and once with the Thai word. "
        f"Prices are baht as plain digits. Returns at most {MAX_RESULTS} products."
    ),
    "strict": True,
    "input_schema": {
        "type": "object",
        "additionalProperties": False,
        "required": ["query", "min_price", "max_price", "in_stock_only"],
        "properties": {
            "query": {"type": "string", "description": "One short keyword; empty for any"},
            "min_price": nullable_string("Lowest price in baht; null when the shopper gave none"),
            "max_price": nullable_string("Highest price in baht; null when the shopper gave none"),
            "in_stock_only": {
                "type": "boolean",
                "description": "true only when the shopper asks for items available now",
            },
        },
    },
}

GET_TOOL: dict[str, Any] = {
    "name": "get_product",
    "description": "Read one product by an id that search_products returned (read-only).",
    "strict": True,
    "input_schema": {
        "type": "object",
        "additionalProperties": False,
        "required": ["id"],
        "properties": {"id": {"type": "string"}},
    },
}


class SearchArgs(BaseModel):
    """The input of search_products. Treat it like an HTTP request body: untrusted."""

    model_config = ConfigDict(extra="forbid", strict=True)

    query: str
    min_price: str | None
    max_price: str | None
    in_stock_only: bool


class GetArgs(BaseModel):
    """The input of get_product."""

    model_config = ConfigDict(extra="forbid", strict=True)

    id: str


def search_params(raw: object) -> dict[str, str]:
    """Check the model's search and turn it into query parameters.

    Args:
        raw: the tool input from the model.

    Returns:
        Parameters for GET /products.

    Raises:
        ToolInputError: the input has the wrong shape or breaks a rule.
    """
    try:
        args = SearchArgs.model_validate(raw)
        low, high = price_bounds(args.min_price, args.max_price)
    except ValidationError:
        # "from None": the Pydantic message quotes the input.
        raise ToolInputError("input does not match the schema") from None
    except PlanError as error:
        raise ToolInputError(str(error)) from None
    query = args.query.strip()
    if len(query) > MAX_TERM_CHARS:
        raise ToolInputError("query too long")
    optional = {
        "q": query,
        "in_stock": "true" if args.in_stock_only else None,
        "min_price_satang": low,
        "max_price_satang": high,
    }
    chosen = {name: str(value) for name, value in optional.items() if value}
    return {**chosen, "limit": str(MAX_RESULTS)}


def product_view(product: ApiProduct) -> dict[str, Any]:
    """Choose what the model sees of a product.

    Args:
        product: from the API.

    Returns:
        The fields, with the price already formatted so the model does no arithmetic.
    """
    return {
        "id": product.id,
        "name": product.name,
        "price_baht": satang_to_baht(product.price_satang),
        "in_stock": product.in_stock,
    }


def search_tool(http: httpx2.Client, raw: object) -> str:
    """Run search_products.

    Args:
        http: the API client.
        raw: the tool input.

    Returns:
        The result as JSON text.

    Raises:
        ToolError: the input or the API answer is not usable.
    """
    page = read_body(get_response(http, "/products", search_params(raw)), ApiPage)
    body = {
        "products": [product_view(item) for item in page.items],
        "more_available": page.next_cursor is not None,
    }
    return json.dumps(body, ensure_ascii=False)


def product_id(raw: object) -> str:
    """Check the input of get_product before it becomes part of a URL.

    Args:
        raw: the tool input.

    Returns:
        The product ID.

    Raises:
        ToolInputError: the input is not a plain ID.
    """
    try:
        args = GetArgs.model_validate(raw)
    except ValidationError:
        raise ToolInputError("input does not match the schema") from None
    if not _PRODUCT_ID.fullmatch(args.id):
        raise ToolInputError("not a product id")
    return args.id


def get_tool(http: httpx2.Client, raw: object) -> str:
    """Run get_product.

    Args:
        http: the API client.
        raw: the tool input.

    Returns:
        The product as JSON text.

    Raises:
        ToolError: bad input, no such product, or an unusable API answer.
    """
    response = get_response(http, f"/products/{product_id(raw)}")
    if response.status_code == 404:
        raise CatalogError("product not found")
    return json.dumps(product_view(read_body(response, ApiProduct)), ensure_ascii=False)


TOOLS: dict[str, Callable[[httpx2.Client, object], str]] = {
    SEARCH_TOOL["name"]: search_tool,
    GET_TOOL["name"]: get_tool,
}
TOOL_DEFINITIONS = [SEARCH_TOOL, GET_TOOL]


def tool_result(tool_use_id: str, content: str, is_error: bool = False) -> dict[str, Any]:
    """Build the block that answers one tool call.

    Args:
        tool_use_id: the id of the call.
        content: the result or the error message.
        is_error: tell the model the call failed.

    Returns:
        A tool_result content block.
    """
    return {
        "type": "tool_result",
        "tool_use_id": tool_use_id,
        "content": content,
        "is_error": is_error,
    }


def run_tool(block: Any, http: httpx2.Client) -> dict[str, Any]:
    """Execute one call the model proposed.

    Args:
        block: a tool_use content block.
        http: the API client.

    Returns:
        The tool_result. Expected failures become error results; a bug still raises.
    """
    handler = TOOLS.get(block.name)
    if handler is None:
        logger.info("tool=unknown outcome=refused")
        return tool_result(block.id, "unknown tool", is_error=True)
    try:
        content = handler(http, block.input)
    except ToolError as error:
        # Never the input: it holds user text.
        logger.info("tool=%s outcome=%s", block.name, type(error).__name__)
        return tool_result(block.id, str(error), is_error=True)
    logger.info("tool=%s outcome=ok", block.name)
    return tool_result(block.id, content)
