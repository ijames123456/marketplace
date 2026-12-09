"""The shape the model returns, and the validated search plan built from it."""

from dataclasses import dataclass
from typing import Any, Literal

from pydantic import BaseModel, ConfigDict

from marketplace_agent.money import MAX_PRICE_SATANG, baht_to_satang, is_zero_amount

MAX_TERMS = 3
MAX_TERM_CHARS = 100  # the API's limit for q, in characters
MAX_UNSUPPORTED = 5
MAX_UNSUPPORTED_CHARS = 100
OTHER_CURRENCY_NOTE = "ราคาในสกุลเงินอื่น"


class ShoppingQueryDraft(BaseModel):
    """What the model returns. Treat it like an HTTP request body: untrusted."""

    # strict: "true" must not silently become True.
    model_config = ConfigDict(extra="forbid", strict=True)

    is_product_search: bool
    search_terms: list[str]
    currency: Literal["THB", "OTHER"]
    min_price: str | None
    max_price: str | None
    in_stock_only: bool
    unsupported: list[str]


def nullable_string(description: str) -> dict[str, Any]:
    """Describe a value that is a string or null.

    Args:
        description: guidance for the model.

    Returns:
        A JSON Schema fragment.
    """
    return {"anyOf": [{"type": "string"}, {"type": "null"}], "description": description}


_STRINGS: dict[str, Any] = {"type": "array", "items": {"type": "string"}}

# Written by hand so it can be read; test_rules.py keeps it in step with the model above.
# Structured output does not enforce lengths or ranges, so those are checked in code below.
QUERY_SCHEMA: dict[str, Any] = {
    "type": "object",
    "additionalProperties": False,
    "required": [
        "is_product_search",
        "search_terms",
        "currency",
        "min_price",
        "max_price",
        "in_stock_only",
        "unsupported",
    ],
    "properties": {
        "is_product_search": {"type": "boolean"},
        "search_terms": {**_STRINGS, "description": "At most 3 short product keywords"},
        "currency": {"type": "string", "enum": ["THB", "OTHER"]},
        "min_price": nullable_string("Lowest price as plain digits, or null"),
        "max_price": nullable_string("Highest price as plain digits, or null"),
        "in_stock_only": {"type": "boolean"},
        "unsupported": {**_STRINGS, "description": "Wishes the search cannot express, in Thai"},
    },
}


class PlanError(ValueError):
    """The draft breaks a rule of the search."""


@dataclass(frozen=True)
class SearchPlan:
    """A validated search.

    Attributes:
        search_terms: keywords; each one is a separate API query.
        in_stock_only: only products with stock.
        min_price_satang: inclusive lower bound, or None.
        max_price_satang: inclusive upper bound, or None.
        unsupported: wishes that will not be applied.
    """

    search_terms: tuple[str, ...]
    in_stock_only: bool
    min_price_satang: int | None
    max_price_satang: int | None
    unsupported: tuple[str, ...]


def clean_terms(terms: list[str]) -> tuple[str, ...]:
    """Trim, deduplicate and limit the keywords.

    Args:
        terms: keywords from the model.

    Returns:
        The keywords in their original order, without blanks or case-insensitive repeats.

    Raises:
        PlanError: too many keywords, or one is too long.
    """
    unique: dict[str, str] = {}
    for term in filter(None, map(str.strip, terms)):
        unique.setdefault(term.casefold(), term)
    if len(unique) > MAX_TERMS:
        raise PlanError("too many search terms")
    if any(len(term) > MAX_TERM_CHARS for term in unique.values()):
        raise PlanError("search term too long")
    return tuple(unique.values())


def clean_unsupported(items: list[str]) -> tuple[str, ...]:
    """Trim and limit the list of wishes that cannot be applied.

    Args:
        items: phrases from the model.

    Returns:
        The non-blank phrases.

    Raises:
        PlanError: too many phrases, or one is too long.
    """
    cleaned = tuple(filter(None, map(str.strip, items)))
    if len(cleaned) > MAX_UNSUPPORTED:
        raise PlanError("too many unsupported items")
    # Model output that gets printed: bound it like any other input.
    if any(len(item) > MAX_UNSUPPORTED_CHARS for item in cleaned):
        raise PlanError("unsupported item too long")
    return cleaned


def _to_satang(amount: str | None) -> int | None:
    """Convert an optional amount.

    Args:
        amount: baht as text, or None.

    Returns:
        Satang, or None when there is no amount. The text "null" counts as no amount:
        Gemini sometimes writes the word as a string instead of a JSON null, and
        rejecting it costs one of the few model rounds. No other word is forgiven.

    Raises:
        PlanError: the amount is not valid.
    """
    if amount is None or amount.strip().casefold() == "null":
        return None
    try:
        return baht_to_satang(amount)
    except ValueError:
        raise PlanError("bad price") from None


def _minimum_to_satang(low: str | None) -> int | None:
    """Convert an optional lower bound.

    Args:
        low: baht as text, or None.

    Returns:
        Satang, or None when there is no lower bound. A zero minimum means "no
        minimum" (models often write "0" instead of null), and no product costs less.

    Raises:
        PlanError: the amount is not valid.
    """
    if low is not None and is_zero_amount(low):
        return None
    return _to_satang(low)


def _maximum_to_satang(high: str | None) -> int | None:
    """Convert an optional upper bound.

    Args:
        high: baht as text, or None.

    Returns:
        Satang, or None when there is no upper bound.

    Raises:
        PlanError: the amount is not valid. A zero gets its own message so the model
            learns to send null for "no limit".
    """
    if high is not None and is_zero_amount(high):
        raise PlanError("maximum price must be above zero")
    return _to_satang(high)


def price_bounds(low: str | None, high: str | None) -> tuple[int | None, int | None]:
    """Convert and check a baht price range.

    Args:
        low: lower bound in baht, or None. Zero counts as no lower bound.
        high: upper bound in baht, or None. Zero is invalid: nothing costs that little.

    Returns:
        (min, max) in satang. A max above any possible price is dropped.

    Raises:
        PlanError: an amount is invalid, impossible, or the range is empty.
    """
    minimum, maximum = _minimum_to_satang(low), _maximum_to_satang(high)
    if minimum is not None and minimum > MAX_PRICE_SATANG:
        raise PlanError("minimum price above any product")
    if maximum is not None and maximum > MAX_PRICE_SATANG:
        maximum = None
    if minimum is not None and maximum is not None and minimum > maximum:
        raise PlanError("empty price range")
    return minimum, maximum


def to_search_plan(draft: ShoppingQueryDraft) -> SearchPlan | None:
    """Turn a draft into a plan.

    Args:
        draft: the parsed model output.

    Returns:
        The plan, or None when the text was not a product search.

    Raises:
        PlanError: the draft breaks a rule.
    """
    if not draft.is_product_search:
        return None
    unsupported = clean_unsupported(draft.unsupported)
    low, high = draft.min_price, draft.max_price
    # The model only labels the currency. Converting needs a dated rate: a business decision.
    if draft.currency == "OTHER":
        low, high = None, None
        # Added after the limit check: the limit is for the model's phrases, not ours.
        unsupported += (OTHER_CURRENCY_NOTE,)
    minimum, maximum = price_bounds(low, high)
    return SearchPlan(
        search_terms=clean_terms(draft.search_terms),
        in_stock_only=draft.in_stock_only,
        min_price_satang=minimum,
        max_price_satang=maximum,
        unsupported=unsupported,
    )


def to_query_params(plan: SearchPlan, limit: int = 20) -> list[dict[str, str]]:
    """Build the query parameters for GET /products.

    Args:
        plan: the validated search.
        limit: page size, 1-100.

    Returns:
        One parameter set per keyword, because the API has no OR; one without q if there are none.
    """
    optional = {
        "in_stock": "true" if plan.in_stock_only else None,
        "min_price_satang": plan.min_price_satang,
        "max_price_satang": plan.max_price_satang,
    }
    base = {"limit": str(limit)}
    base.update({name: str(value) for name, value in optional.items() if value is not None})
    return [{"q": term, **base} for term in plan.search_terms] or [base]
