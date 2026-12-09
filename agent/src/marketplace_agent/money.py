"""Money conversion. The model only copies amounts; this code does the arithmetic."""

import re
from decimal import Decimal

# Same limit as the price validation in api/internal/catalog.
MAX_PRICE_SATANG = 100_000_000

# Decimal alone would also accept "1e3" and "Infinity".
_BAHT = re.compile(r"[0-9]+(\.[0-9]{1,2})?")
# The zero case of _BAHT: keep the two in step, so "is zero" never accepts what is not an amount.
_ZERO = re.compile(r"0+(\.0{1,2})?")


def _clean(amount: str) -> str:
    """Remove what people add around an amount.

    Args:
        amount: baht as text.

    Returns:
        The text without surrounding spaces and thousands separators.
    """
    return amount.strip().replace(",", "")


def is_zero_amount(amount: str) -> bool:
    """Tell a zero amount, such as "0" or "0.00", from a bad one.

    Args:
        amount: baht as text.

    Returns:
        True when the text is a valid amount equal to zero.
    """
    return bool(_ZERO.fullmatch(_clean(amount)))


def baht_to_satang(amount: str) -> int:
    """Convert a baht amount to satang.

    Args:
        amount: baht as text, such as "2,000" or "19.50".

    Returns:
        The amount in satang, greater than zero.

    Raises:
        ValueError: the text is not a positive amount with at most two decimals.
    """
    cleaned = _clean(amount)
    if not _BAHT.fullmatch(cleaned):
        # The text is not echoed: it comes from the user via the model.
        raise ValueError("not a baht amount")
    satang = int(Decimal(cleaned) * 100)
    if satang <= 0:
        raise ValueError("amount must be positive")
    return satang


def satang_to_baht(satang: int) -> str:
    """Format an amount for people.

    Args:
        satang: a price, zero or more.

    Returns:
        Baht with thousands separators and two decimals, such as "1,890.00".
    """
    return f"{satang // 100:,}.{satang % 100:02d}"
