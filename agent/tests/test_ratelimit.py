"""The per-shopper token bucket."""

import threading

import pytest
from fakes import FakeClock

from marketplace_agent.ratelimit import TokenBucketLimiter


@pytest.mark.parametrize(
    ("capacity", "rate", "users"), [(0, 1.0, 10), (1, 0.0, 10), (1, -1.0, 10), (1, 1.0, 0)]
)
def test_bad_settings_are_refused(capacity: int, rate: float, users: int) -> None:
    """A zero rate would divide by zero on the first refusal; refuse it at the start.

    Args:
        capacity: burst size.
        rate: tokens per second.
        users: shoppers to remember.
    """
    with pytest.raises(ValueError):
        TokenBucketLimiter(capacity, rate, users, FakeClock())


def test_burst_then_refuse() -> None:
    """Three questions are allowed at once; the fourth waits one refill period."""
    clock = FakeClock()
    limiter = TokenBucketLimiter(3, 0.5, 100, clock)
    assert [limiter.take("a") for _ in range(3)] == [0.0, 0.0, 0.0]
    assert limiter.take("a") == 2.0
    assert limiter.wait_time("a") == 2.0


def test_refill_over_time() -> None:
    """Half a token per second: after 2 s one question is allowed again, not two."""
    clock = FakeClock()
    limiter = TokenBucketLimiter(3, 0.5, 100, clock)
    for _ in range(3):
        limiter.take("a")
    clock.now += 2.0
    assert limiter.take("a") == 0.0
    assert limiter.take("a") > 0


def test_the_bucket_never_holds_more_than_its_capacity() -> None:
    """A long quiet time does not save up more than the burst."""
    clock = FakeClock()
    limiter = TokenBucketLimiter(2, 1.0, 100, clock)
    clock.now += 1000
    assert [limiter.take("a") for _ in range(3)] == [0.0, 0.0, 1.0]


def test_a_refused_take_spends_nothing() -> None:
    """A refusal does not push the wait further away."""
    clock = FakeClock()
    limiter = TokenBucketLimiter(1, 1.0, 100, clock)
    limiter.take("a")
    assert [limiter.take("a") for _ in range(5)] == [1.0] * 5


def test_shoppers_are_independent() -> None:
    """One shopper's burst does not use another's tokens."""
    limiter = TokenBucketLimiter(1, 0.1, 100, FakeClock())
    assert limiter.take("a") == 0.0
    assert limiter.take("a") > 0
    assert limiter.take("b") == 0.0


def test_memory_is_bounded_and_the_oldest_is_forgotten() -> None:
    """Above max_users the least recently used shopper is dropped."""
    limiter = TokenBucketLimiter(1, 0.001, 2, FakeClock())
    for user in ("a", "b", "c"):
        limiter.take(user)
    assert len(limiter._buckets) == 2
    # "a" was forgotten, so it has a full bucket again; "c" is remembered and empty.
    assert limiter.wait_time("a") == 0.0
    assert limiter.wait_time("c") > 0


def test_threads_cannot_overspend() -> None:
    """Twenty threads race for five tokens: exactly five win."""
    limiter = TokenBucketLimiter(5, 0.0001, 100, FakeClock())
    results: list[float] = []
    start = threading.Barrier(20)

    def grab() -> None:
        """Wait for the others, then take one token."""
        start.wait()
        results.append(limiter.take("a"))

    threads = [threading.Thread(target=grab) for _ in range(20)]
    for thread in threads:
        thread.start()
    for thread in threads:
        thread.join()
    assert results.count(0.0) == 5
