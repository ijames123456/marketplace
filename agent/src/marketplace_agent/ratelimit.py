"""A per-shopper limit on how often questions may be asked."""

import threading
import time
from collections import OrderedDict
from collections.abc import Callable


class TokenBucketLimiter:
    """Each shopper has a bucket that holds up to `capacity` tokens and refills steadily.

    A question costs one token. Compared with a "N per minute" counter, a bucket allows a
    short burst, needs only two numbers per shopper, and has no edge where the counter
    resets and twice the limit gets through.
    """

    def __init__(
        self,
        capacity: int,
        per_second: float,
        max_users: int,
        clock: Callable[[], float] = time.monotonic,
    ) -> None:
        """Create the limiter.

        Args:
            capacity: the burst size, and the most tokens a bucket holds.
            per_second: tokens added per second.
            max_users: how many shoppers to remember.
            clock: monotonic seconds; tests pass a fake.

        Raises:
            ValueError: capacity or max_users is below 1, or per_second is not above 0.
        """
        # per_second feeds a division in _wait; zero would crash on the first refusal.
        if capacity < 1 or max_users < 1 or per_second <= 0:
            raise ValueError("capacity and max_users must be 1 or more, per_second above 0")
        self._capacity = capacity
        self._rate = per_second
        self._max_users = max_users
        self._clock = clock
        self._lock = threading.Lock()
        # user -> (tokens, time of that count). Least recently used first.
        self._buckets: OrderedDict[str, tuple[float, float]] = OrderedDict()

    def _refilled(self, user_id: str) -> float:
        """Count the tokens a shopper has now.

        Args:
            user_id: the shopper. The caller holds the lock.

        Returns:
            Tokens now. An unknown shopper has a full bucket. Forgetting one whose bucket
            has refilled changes nothing; forgetting one who is still drained (only when
            more than max_users shoppers are active) hands them a fresh burst.
        """
        now = self._clock()
        tokens, last = self._buckets.get(user_id, (float(self._capacity), now))
        return min(float(self._capacity), tokens + (now - last) * self._rate)

    def _wait(self, tokens: float) -> float:
        """Convert a token count to a wait.

        Args:
            tokens: what the shopper has.

        Returns:
            0 when a token can be spent, otherwise seconds until one can.
        """
        return 0.0 if tokens >= 1 else (1 - tokens) / self._rate

    def wait_time(self, user_id: str) -> float:
        """Look, without spending.

        Args:
            user_id: the shopper.

        Returns:
            0 when a question is allowed now, otherwise seconds to wait.
        """
        with self._lock:
            return self._wait(self._refilled(user_id))

    def take(self, user_id: str) -> float:
        """Spend one token if there is one. Check and spend are one step.

        Args:
            user_id: the shopper.

        Returns:
            0 when the token was spent, otherwise seconds to wait (nothing was spent).
        """
        with self._lock:
            tokens = self._refilled(user_id)
            wait = self._wait(tokens)
            if wait == 0.0:
                tokens -= 1
            self._buckets[user_id] = (tokens, self._clock())
            self._buckets.move_to_end(user_id)
            self._evict()
            return wait

    def _evict(self) -> None:
        """Forget the shoppers who asked longest ago, so memory stays bounded."""
        while len(self._buckets) > self._max_users:
            self._buckets.popitem(last=False)
