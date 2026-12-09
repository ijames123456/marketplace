"""Retry a model call that failed for a reason that may pass: the same policy for every provider.

Only the request that opens a call is retried. Once the first byte of the answer has been
read, text may already be on the shopper's screen and billed, so a failure then is final.
"""

import logging
import random
import time
from collections.abc import Callable
from dataclasses import dataclass
from typing import Any

import anthropic

from marketplace_agent.config import (
    BACKOFF_BASE,
    BACKOFF_CAP,
    MAX_RETRY_AFTER,
    MODEL_ATTEMPTS,
    RATE_LIMIT_FLOOR,
    RETRY_DEADLINE,
)
from marketplace_agent.openai_compat import LLMError, parse_retry_after

logger = logging.getLogger(__name__)

# Request timeout, conflict, rate limit, and every server-side failure (529 "overloaded"
# included). 400, 401, 403, 404, 413 and 422 would fail the same way again.
RETRYABLE_STATUSES = frozenset({408, 409, 429})


@dataclass(frozen=True)
class RetryPolicy:
    """How hard to try.

    Attributes:
        attempts: calls in total, the first one included.
        base: seconds the wait ceiling starts from; it doubles after each failure.
        cap: the largest wait ceiling.
        deadline: seconds after the first call by which the last wait must end.
        max_retry_after: a Retry-After above this is not obeyed; we give up instead.
        rate_limit_floor: seconds waited, before the jitter, after a 429 with no Retry-After.
    """

    attempts: int = MODEL_ATTEMPTS
    base: float = BACKOFF_BASE
    cap: float = BACKOFF_CAP
    deadline: float = RETRY_DEADLINE
    max_retry_after: float = MAX_RETRY_AFTER
    rate_limit_floor: float = RATE_LIMIT_FLOOR


@dataclass(frozen=True)
class Transient:
    """A failure that may pass.

    Attributes:
        status: the HTTP status, or None for a network failure.
        retry_after: seconds the provider asked for, if it said so.
    """

    status: int | None
    retry_after: float | None


def _status_is_transient(status: int) -> bool:
    """Decide from the HTTP status.

    Args:
        status: the response status.

    Returns:
        True for 408, 409, 429 and 5xx.
    """
    return status in RETRYABLE_STATUSES or status >= 500


def transient(error: Exception) -> Transient | None:
    """Tell a failure that may pass from one that will not.

    Args:
        error: what a model call raised.

    Returns:
        The details when a retry makes sense, otherwise None. Refusals, bad output and
        4xx other than the ones above are never retried: they would repeat, and cost money.
    """
    if isinstance(error, anthropic.APIConnectionError):
        return Transient(None, None)
    if isinstance(error, anthropic.APIStatusError):
        wait = parse_retry_after(error.response.headers.get("retry-after"))
        return (
            Transient(error.status_code, wait) if _status_is_transient(error.status_code) else None
        )
    if isinstance(error, LLMError):
        if error.status is not None and not _status_is_transient(error.status):
            return None
        return Transient(error.status, error.retry_after)
    return None


def backoff(attempt: int, policy: RetryPolicy, rand: Callable[[float, float], float]) -> float:
    """Pick how long to wait: exponential ceiling, full jitter.

    Args:
        attempt: how many calls have failed so far, minus one (0 after the first failure).
        policy: the limits.
        rand: returns a number between two bounds; random.uniform in production.

    Returns:
        Seconds. The jitter keeps shoppers who failed together from retrying together.
    """
    return rand(0.0, min(policy.cap, policy.base * 2**attempt))


def next_delay(
    error: Exception,
    attempt: int,
    started: float,
    policy: RetryPolicy,
    clock: Callable[[], float],
    rand: Callable[[float, float], float],
) -> float | None:
    """Decide whether to try again, and after how long.

    Args:
        error: what the call raised.
        attempt: zero-based index of the call that failed.
        started: clock() when the first call began.
        policy: the limits.
        clock: monotonic seconds.
        rand: see backoff.

    Returns:
        Seconds to wait, or None to give up: not transient, attempts used up, a
        Retry-After that is too long, or a wait that would pass the deadline.
    """
    return plan_delay(transient(error), attempt, started, policy, clock, rand)


def _server_wait(details: Transient, delay: float, policy: RetryPolicy) -> float | None:
    """Combine our backoff with what the provider asked for.

    Args:
        details: the failure.
        delay: our own backoff wait.
        policy: the limits.

    Returns:
        The wait, or None when the provider asks for more than we are willing to sleep.
    """
    if details.retry_after is None:
        # A 429 with no hint: a wait of a few tenths of a second would only hit the limit again.
        # The floor comes first and the jitter is added on top, so shoppers who were refused
        # together still retry at different moments.
        return policy.rate_limit_floor + delay if details.status == 429 else delay
    if details.retry_after > policy.max_retry_after:
        return None
    return max(delay, details.retry_after)


def plan_delay(
    details: Transient | None,
    attempt: int,
    started: float,
    policy: RetryPolicy,
    clock: Callable[[], float],
    rand: Callable[[float, float], float],
) -> float | None:
    """Like next_delay, for a failure that transient() has already classified.

    Args:
        details: what transient() returned for the error.
        attempt: zero-based index of the call that failed.
        started: clock() when the question began.
        policy: the limits.
        clock: monotonic seconds.
        rand: see backoff.

    Returns:
        Seconds to wait, or None to give up.
    """
    if details is None or attempt + 1 >= policy.attempts:
        return None
    delay = _server_wait(details, backoff(attempt, policy, rand), policy)
    if delay is None or clock() - started + delay > policy.deadline:
        return None
    return delay


def no_notice(delay: float) -> None:
    """Ignore that a wait is about to start.

    Args:
        delay: seconds of the wait.
    """


class RetryingMessages:
    """Wraps a `messages` client. Same surface, so callers do not know retries exist.

    Use one instance per question: the deadline starts at its first call and never resets.
    """

    def __init__(
        self,
        inner: Any,
        policy: RetryPolicy,
        clock: Callable[[], float] = time.monotonic,
        sleep: Callable[[float], None] = time.sleep,
        rand: Callable[[float, float], float] = random.uniform,
        on_retry: Callable[[float], None] = no_notice,
    ) -> None:
        """Wrap a client.

        Args:
            inner: client.beta.messages, or a fake.
            policy: the limits.
            clock: monotonic seconds. Tests pass a fake so nothing really waits.
            sleep: waits. Tests pass a fake that moves the fake clock.
            rand: see backoff.
            on_retry: called with the wait before each sleep, and with 0.0 after it. The
                server uses it to write a ping, which fails once the browser has left. Best
                effort: the first write after a peer closes often succeeds, so a browser that
                left during a wait may be noticed one write late, after the next request.
        """
        self._inner = inner
        self._policy = policy
        self._clock = clock
        self._sleep = sleep
        self._rand = rand
        self._on_retry = on_retry
        # Set by the first call. One instance serves one question, and the question may make
        # several model calls (tool rounds): the deadline covers all of them, not each one.
        self._started: float | None = None

    def attempt(self, send: Callable[[], Any]) -> Any:
        """Run one request, retrying while the policy allows.

        Args:
            send: sends the request and returns what came back.

        Returns:
            What send returned.

        Raises:
            Exception: the last failure, when it is not worth another try.
        """
        if self._started is None:
            self._started = self._clock()
        failed = 0
        while True:
            try:
                return send()
            except Exception as error:
                self._pause(error, failed, self._started)
            failed += 1

    def _pause(self, error: Exception, failed: int, started: float) -> None:
        """Wait before the next try, or re-raise the error.

        Args:
            error: what the call raised.
            failed: zero-based index of the call that failed.
            started: clock() when the question began.

        Raises:
            Exception: error itself, when the policy says to give up.
        """
        details = transient(error)
        delay = plan_delay(details, failed, started, self._policy, self._clock, self._rand)
        if details is None or delay is None:
            raise error
        # Status only: the message of an error can quote the request.
        logger.info("model retry attempt=%d status=%s wait=%.1f", failed + 2, details.status, delay)
        self._on_retry(delay)
        self._sleep(delay)
        # The wait can last seconds: ping again before the next request, which is billed. A
        # ping only fails after the peer's reset has arrived, so this narrows the gap without
        # closing it; a real check would need to peek at the socket (not done, not tested).
        self._on_retry(0.0)

    def create(self, **kwargs: Any) -> Any:
        """Send one request, without streaming.

        Args:
            **kwargs: Messages API parameters.

        Returns:
            The response message.
        """
        return self.attempt(lambda: self._inner.create(**kwargs))

    def stream(self, **kwargs: Any) -> "RetryingStream":
        """Prepare a streamed request.

        Args:
            **kwargs: Messages API parameters.

        Returns:
            A context manager. The request is sent, and retried, when it is entered.
        """
        return RetryingStream(self, kwargs)


class RetryingStream:
    """A stream whose opening request is retried and whose reading is not."""

    def __init__(self, owner: RetryingMessages, kwargs: dict[str, Any]) -> None:
        """Remember the request. Nothing is sent yet.

        Args:
            owner: the wrapper that holds the policy.
            kwargs: Messages API parameters.
        """
        self._owner = owner
        self._kwargs = kwargs
        self._manager: Any = None
        self._stream: Any = None

    def _open(self) -> Any:
        """Send the request once.

        Returns:
            What the inner context manager's __enter__ gives: the stream to read.
        """
        # A new manager per try: the SDK's one is meant to be entered once.
        self._manager = self._owner._inner.stream(**self._kwargs)
        return self._manager.__enter__()

    def __enter__(self) -> "RetryingStream":
        """Send the request, retrying a failure.

        Returns:
            This object.
        """
        self._stream = self._owner.attempt(self._open)
        return self

    def __exit__(self, *exc_info: Any) -> None:
        """Close the inner stream, which closes its connection.

        Args:
            *exc_info: passed on.
        """
        if self._manager is not None and self._stream is not None:
            self._manager.__exit__(*exc_info)

    def __iter__(self) -> Any:
        """Yield events. A failure here is not retried.

        Returns:
            The inner iterator.
        """
        return iter(self._stream)

    def get_final_message(self) -> Any:
        """Give the finished message.

        Returns:
            The inner stream's message.
        """
        return self._stream.get_final_message()
