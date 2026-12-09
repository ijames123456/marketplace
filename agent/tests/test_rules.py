"""Settings, money, schema and search rules."""

from collections.abc import Iterator
from typing import Any

import pytest
from fakes import draft_json

from marketplace_agent.config import load_settings
from marketplace_agent.money import baht_to_satang
from marketplace_agent.query import (
    OTHER_CURRENCY_NOTE,
    QUERY_SCHEMA,
    PlanError,
    SearchPlan,
    ShoppingQueryDraft,
    price_bounds,
    to_query_params,
    to_search_plan,
)
from marketplace_agent.tools import ToolInputError, search_params

UNSUPPORTED_KEYWORDS = {"minimum", "maximum", "minLength", "maxLength", "minItems", "maxItems"}


def plan_for(**changes: object) -> SearchPlan | None:
    """Build a plan from a changed headphone draft.

    Args:
        **changes: draft fields to replace.

    Returns:
        The plan.
    """
    return to_search_plan(ShoppingQueryDraft.model_validate_json(draft_json(**changes)))


def walk(node: Any) -> Iterator[dict[str, Any]]:
    """Visit every object in a schema.

    Args:
        node: any JSON value.

    Yields:
        Each dictionary, outermost first.
    """
    if isinstance(node, dict):
        yield node
        node = list(node.values())
    for child in node if isinstance(node, list) else []:
        yield from walk(child)


def test_schema_matches_the_model() -> None:
    """Same fields, all required."""
    fields = set(ShoppingQueryDraft.model_fields)
    assert set(QUERY_SCHEMA["properties"]) == fields
    assert set(QUERY_SCHEMA["required"]) == fields


def test_schema_is_closed_and_uses_supported_keywords() -> None:
    """Structured output needs closed objects and does not enforce length limits."""
    nodes = list(walk(QUERY_SCHEMA))
    objects = [node for node in nodes if node.get("type") == "object"]
    assert objects
    assert all(node["additionalProperties"] is False for node in objects)
    assert not any(UNSUPPORTED_KEYWORDS & node.keys() for node in nodes)


def test_settings_defaults_and_overrides() -> None:
    """Defaults apply when empty; variables override them."""
    defaults = load_settings({})
    assert (defaults.model, defaults.effort, defaults.use_fallbacks) == (
        "claude-opus-5-5",
        "medium",
        True,
    )
    changed = load_settings({"AGENT_MODEL": "claude-haiku-5-5", "AGENT_FALLBACKS": "off"})
    assert (changed.model, changed.use_fallbacks) == ("claude-haiku-5-5", False)
    assert load_settings({"AGENT_MODEL": "claude-haiku-5-5"}).use_fallbacks is False
    assert load_settings({"AGENT_FALLBACKS": "off"}).use_fallbacks is False


def test_unknown_effort_is_rejected() -> None:
    """A typo fails before any call."""
    with pytest.raises(ValueError):
        load_settings({"AGENT_EFFORT": "extreme"})


@pytest.mark.parametrize(
    ("amount", "satang"), [("2000", 200000), ("2,000", 200000), ("19.5", 1950), (" 19.50 ", 1950)]
)
def test_baht_to_satang(amount: str, satang: int) -> None:
    """Valid amounts convert exactly.

    Args:
        amount: input text.
        satang: expected value.
    """
    assert baht_to_satang(amount) == satang


@pytest.mark.parametrize("amount", ["0", "-5", "1.234", "1e3", "2k", "abc", ""])
def test_baht_to_satang_rejects(amount: str) -> None:
    """Anything else fails.

    Args:
        amount: input text.
    """
    with pytest.raises(ValueError):
        baht_to_satang(amount)


def test_plan_with_a_zero_minimum_has_no_minimum() -> None:
    """The CLI path (to_search_plan) agrees with the tool path."""
    plan = plan_for(min_price="0", max_price="2000")

    assert plan is not None
    assert (plan.min_price_satang, plan.max_price_satang) == (None, 200000)


def test_other_currency_with_a_zero_minimum_keeps_the_note() -> None:
    """Documents the order: the prices are dropped before the check, so the note stays.

    This does not guard the zero-minimum change, because the zero never reaches it.
    It does pin that even a refused maximum ("0") is dropped for another currency.
    """
    plan = plan_for(currency="OTHER", min_price="0", max_price="0")

    assert plan is not None
    assert plan.unsupported == (OTHER_CURRENCY_NOTE,)


def test_search_params_explain_a_zero_maximum() -> None:
    """The model reads this message, so it must say what to send instead."""
    raw = {"query": "x", "min_price": None, "max_price": "0", "in_stock_only": False}

    with pytest.raises(ToolInputError, match="above zero"):
        search_params(raw)


@pytest.mark.parametrize("minimum", ["0", "0.00", " 0 ", "000", "0,0", "0.0", "0,000"])
def test_zero_minimum_means_no_minimum(minimum: str) -> None:
    """Gemini writes "0" for "no minimum"; no product costs less, so it is no bound.

    Args:
        minimum: a zero amount.
    """
    assert price_bounds(minimum, "2000") == (None, 200000)
    assert price_bounds(minimum, None) == (None, None)


@pytest.mark.parametrize("word", ["null", "NULL", " Null "])
def test_the_word_null_means_no_bound(word: str) -> None:
    """Gemini sometimes sends the string "null" instead of a JSON null.

    Args:
        word: the word, in any case.
    """
    assert price_bounds(word, "2000") == (None, 200000)
    assert price_bounds(None, word) == (None, None)
    assert price_bounds(word, word) == (None, None)


@pytest.mark.parametrize("word", ["nul", "none", "nil", "undefined", "null null"])
def test_other_words_are_still_bad_prices(word: str) -> None:
    """Only the exact word "null" is forgiven.

    Args:
        word: a word that is not a price.
    """
    with pytest.raises(PlanError, match="bad price"):
        price_bounds(word, None)
    with pytest.raises(PlanError, match="bad price"):
        price_bounds(None, word)


# "٠" is the Arabic-Indic zero: a switch from [0-9] to \d in money.py would accept it.
@pytest.mark.parametrize("low", ["-1", "-0", "abc", "0.001", "", "٠", "0.", ".0"])
def test_bad_minimum_is_still_rejected(low: str) -> None:
    """Only zero is forgiven.

    Args:
        low: an amount that is not valid.
    """
    with pytest.raises(PlanError):
        price_bounds(low, None)


@pytest.mark.parametrize("high", ["0", "0.00", "0,0"])
def test_zero_maximum_is_rejected_with_a_hint(high: str) -> None:
    """A maximum of zero matches nothing, so it is a mistake, not "no limit".

    Args:
        high: a zero amount.
    """
    with pytest.raises(PlanError, match="above zero"):
        price_bounds(None, high)


def test_other_bad_maximum_keeps_the_generic_message() -> None:
    """Only zero gets the hint."""
    with pytest.raises(PlanError, match="bad price"):
        price_bounds(None, "abc")


def test_search_params_accept_a_zero_minimum() -> None:
    """The tool the model calls takes min_price "0" and sends no minimum."""
    raw = {"query": "x", "min_price": "0", "max_price": "2000", "in_stock_only": False}

    assert search_params(raw) == {"q": "x", "max_price_satang": "200000", "limit": "10"}


def test_headphone_plan_and_queries() -> None:
    """One query per term, in satang, with in_stock only when asked."""
    plan = plan_for(search_terms=["Headphones", " headphones ", "หูฟัง"], in_stock_only=True)
    assert plan is not None
    assert plan.max_price_satang == 200000
    assert to_query_params(plan) == [
        {"q": "Headphones", "limit": "20", "in_stock": "true", "max_price_satang": "200000"},
        {"q": "หูฟัง", "limit": "20", "in_stock": "true", "max_price_satang": "200000"},
    ]


def test_no_terms_gives_one_query_without_q() -> None:
    """A price-only request still searches."""
    plan = plan_for(search_terms=[])
    assert plan is not None
    assert to_query_params(plan) == [{"limit": "20", "max_price_satang": "200000"}]


def test_not_a_search() -> None:
    """Off-topic text gives no plan."""
    assert plan_for(is_product_search=False) is None


def test_other_currency_drops_the_price() -> None:
    """50 dollars must not become 50 baht."""
    plan = plan_for(currency="OTHER", max_price="50")
    assert plan is not None
    assert (plan.min_price_satang, plan.max_price_satang) == (None, None)
    assert plan.unsupported == (OTHER_CURRENCY_NOTE,)


@pytest.mark.parametrize(
    "changes",
    [
        {"search_terms": ["a", "b", "c", "d"]},
        {"search_terms": ["ก" * 101]},
        {"min_price": "3000", "max_price": "2000"},
        {"min_price": "3000000", "max_price": None},
        {"max_price": "0"},
        {"unsupported": ["a"] * 6},
        {"unsupported": ["a" * 101]},
    ],
)
def test_rule_violations(changes: dict[str, object]) -> None:
    """Drafts that match the schema can still be wrong.

    Args:
        changes: the bad fields.
    """
    with pytest.raises(PlanError):
        plan_for(**changes)


def test_limits_at_the_edge() -> None:
    """100 Thai characters pass; a max above any price is dropped."""
    plan = plan_for(search_terms=["ก" * 100], max_price="3000000")
    assert plan is not None
    assert plan.max_price_satang is None


def test_both_bounds_are_sent() -> None:
    """The API filters by price, so the bounds travel with each query."""
    plan = plan_for(search_terms=[], min_price="100", max_price="2000")
    assert plan is not None
    assert to_query_params(plan) == [
        {"limit": "20", "min_price_satang": "10000", "max_price_satang": "200000"}
    ]
