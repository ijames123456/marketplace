"""Retry policy: which errors, how long to wait, and where it stops."""

import json
import logging
from typing import Any

import anthropic
import httpx2
import pytest
from fakes import FakeClock, FakeMessages, FakeStream, FlakyMessages, response

from marketplace_agent.chat_events import ClientGone
from marketplace_agent.extract import InvalidOutputError, RefusedError
from marketplace_agent.openai_compat import (
    ChatClient,
    LLMError,
    hinted_wait,
    parse_retry_after,
    parse_retry_delay,
)
from marketplace_agent.retry import (
    RetryingMessages,
    RetryPolicy,
    Transient,
    backoff,
    next_delay,
    transient,
)

REQUEST = httpx2.Request("POST", "https://api.test/v1/messages")
POLICY = RetryPolicy(attempts=3, base=1.0, cap=8.0, deadline=20.0, max_retry_after=10.0)


def upper(low: float, high: float) -> float:
    """Stand in for random.uniform: the worst case, so the numbers are predictable.

    Args:
        low: ignored.
        high: the bound.

    Returns:
        high.
    """
    return high


def status_error(status: int, retry_after: str | None = None) -> anthropic.APIStatusError:
    """Build an SDK status error.

    Args:
        status: the HTTP status.
        retry_after: a Retry-After header value, if any.

    Returns:
        The error, as the SDK raises it.
    """
    headers = {} if retry_after is None else {"retry-after": retry_after}
    reply = httpx2.Response(status, headers=headers, request=REQUEST)
    return anthropic.APIStatusError("m", response=reply, body=None)


def make(failures: list[Exception], clock: FakeClock, **extra: Any) -> tuple[Any, FlakyMessages]:
    """Build a retrying client over a flaky fake.

    Args:
        failures: what the first calls raise.
        clock: the fake time.
        **extra: more arguments for RetryingMessages.

    Returns:
        The client and the flaky fake behind it.
    """
    flaky = FlakyMessages(failures, FakeMessages(response("ok"), response("ok")))
    messages = RetryingMessages(flaky, POLICY, clock=clock, sleep=clock.sleep, rand=upper, **extra)
    return messages, flaky


@pytest.mark.parametrize("status", [408, 409, 429, 500, 502, 503, 529])
def test_transient_statuses(status: int) -> None:
    """Statuses that can pass are retried, from the SDK and from the adapter alike.

    Args:
        status: the HTTP status.
    """
    assert transient(status_error(status)) == Transient(status, None)
    assert transient(LLMError("x", status)) == Transient(status, None)


@pytest.mark.parametrize("status", [400, 401, 403, 404, 413, 422])
def test_permanent_statuses(status: int) -> None:
    """Statuses that would fail the same way again are not retried.

    Args:
        status: the HTTP status.
    """
    assert transient(status_error(status)) is None
    assert transient(LLMError("x", status)) is None


def test_network_failures_and_other_errors() -> None:
    """No answer at all can pass; a bad or refused answer would only repeat."""
    assert transient(anthropic.APIConnectionError(request=REQUEST)) == Transient(None, None)
    assert transient(anthropic.APITimeoutError(request=REQUEST)) == Transient(None, None)
    assert transient(LLMError("unreachable")) == Transient(None, None)
    assert transient(InvalidOutputError("x")) is None
    assert transient(RefusedError("x")) is None
    assert transient(ValueError("x")) is None


@pytest.mark.parametrize(
    ("value", "seconds"),
    [
        ("3", 3.0),
        (" 2.5 ", 2.5),
        ("0", 0.0),
        ("-1", None),
        ("", None),
        ("nan", None),
        ("inf", None),
        ("Wed, 21 Oct 2026 07:28:00 GMT", None),
        (None, None),
    ],
)
def test_parse_retry_after(value: str | None, seconds: float | None) -> None:
    """Only a plain, finite, non-negative number is believed.

    Args:
        value: the header.
        seconds: what it parses to.
    """
    assert parse_retry_after(value) == seconds


def test_retry_after_is_read_from_the_sdk_error() -> None:
    """The header of a 429 reaches the policy."""
    assert transient(status_error(429, "7")) == Transient(429, 7.0)


def test_backoff_doubles_and_stops_at_the_cap() -> None:
    """The ceiling is base * 2**n, never above cap; jitter picks below it."""
    assert [backoff(n, POLICY, upper) for n in range(5)] == [1.0, 2.0, 4.0, 8.0, 8.0]
    assert backoff(2, POLICY, lambda low, high: low) == 0.0


def test_success_after_two_failures() -> None:
    """Two transient failures, then the answer; the waits are 1 s and 2 s."""
    clock = FakeClock()
    failures = [status_error(503), anthropic.APIConnectionError(request=REQUEST)]
    messages, flaky = make(failures, clock)
    assert messages.create(model="m").content[1].text == "ok"
    assert clock.sleeps == [1.0, 2.0]
    assert flaky.enter_calls == 3


def test_gives_up_when_attempts_are_used() -> None:
    """The third failure is raised, after two waits."""
    clock = FakeClock()
    messages, flaky = make([status_error(503)] * 3, clock)
    with pytest.raises(anthropic.APIStatusError):
        messages.create(model="m")
    assert clock.sleeps == [1.0, 2.0]
    assert flaky.enter_calls == 3


def test_a_permanent_error_is_raised_at_once() -> None:
    """A 400 is raised on the first call, without waiting."""
    clock = FakeClock()
    messages, flaky = make([status_error(400)], clock)
    with pytest.raises(anthropic.APIStatusError):
        messages.create(model="m")
    assert clock.sleeps == []
    assert flaky.enter_calls == 1


def test_retry_after_sets_the_wait() -> None:
    """A longer Retry-After wins over the backoff."""
    clock = FakeClock()
    messages, _ = make([status_error(429, "5")], clock)
    messages.create(model="m")
    assert clock.sleeps == [5.0]


def test_retry_after_above_the_limit_means_give_up() -> None:
    """Sleeping 60 s would hold a slot and a thread; the error is raised instead."""
    clock = FakeClock()
    messages, flaky = make([status_error(429, "60")], clock)
    with pytest.raises(anthropic.APIStatusError):
        messages.create(model="m")
    assert clock.sleeps == []
    assert flaky.enter_calls == 1


def lower(low: float, high: float) -> float:
    """Stand in for random.uniform: the luckiest case, zero jitter.

    Args:
        low: the bound.
        high: ignored.

    Returns:
        low.
    """
    return low


def test_a_429_without_retry_after_waits_the_floor_plus_jitter() -> None:
    """Gemini sends no hint: even with no jitter the wait is the floor, not a blink."""
    clock = FakeClock()
    flaky = FlakyMessages([status_error(429)], FakeMessages(response("ok")))
    messages = RetryingMessages(flaky, POLICY, clock=clock, sleep=clock.sleep, rand=lower)
    messages.create(model="m")
    assert clock.sleeps == [POLICY.rate_limit_floor]
    # Worst jitter after the first failure is base (1 s): the floor stays underneath it.
    assert (
        next_delay(status_error(429), 0, 0.0, POLICY, clock, upper) == POLICY.rate_limit_floor + 1
    )


def test_the_floor_is_only_for_a_429_without_a_hint() -> None:
    """A 503 keeps the plain backoff; Retry-After is trusted, below the floor or above it."""
    floor = POLICY.rate_limit_floor
    assert next_delay(status_error(503), 0, 0.0, POLICY, FakeClock(), lower) == 0.0
    assert next_delay(status_error(429), 0, 0.0, POLICY, FakeClock(), lower) == floor
    assert next_delay(status_error(429, "1"), 0, 0.0, POLICY, FakeClock(), lower) == 1.0
    assert next_delay(status_error(429, "9"), 0, 0.0, POLICY, FakeClock(), lower) == 9.0


def test_the_adapter_429_gets_the_floor_too() -> None:
    """Gemini's 429 arrives as LLMError, not as an SDK error; the floor applies to it."""
    floor = POLICY.rate_limit_floor
    assert next_delay(LLMError("x", 429), 0, 0.0, POLICY, FakeClock(), lower) == floor
    assert next_delay(LLMError("x", 429, 2.0), 0, 0.0, POLICY, FakeClock(), lower) == 2.0
    assert next_delay(LLMError("x", 503), 0, 0.0, POLICY, FakeClock(), lower) == 0.0


def test_three_tries_with_floor_waits_fit_the_deadline() -> None:
    """The defaults, worst jitter, calls of 1 s each: all three tries run."""
    clock = FakeClock()
    policy = RetryPolicy()
    messages = RetryingMessages(None, policy, clock=clock, sleep=clock.sleep, rand=upper)
    calls: list[int] = []

    def send() -> str:
        """Take 1 s, then fail twice with a 429 and succeed the third time.

        Returns:
            "ok" on the third call.

        Raises:
            Exception: a 429 without a hint on the first two calls.
        """
        calls.append(1)
        clock.now += 1.0
        if len(calls) < 3:
            raise status_error(429)
        return "ok"

    assert messages.attempt(send) == "ok"
    # 1 + 6 + 1 + 7 + 1 = 16 s, inside the 20 s deadline: all three tries ran.
    assert clock.sleeps == [6.0, 7.0]
    assert clock.now == 16.0


def test_a_slow_call_can_use_up_the_deadline_before_the_third_try() -> None:
    """With calls of 4 s the second wait would end at 4+6+4+7 = 21 s > 20 s: no third try."""
    clock = FakeClock()
    messages = RetryingMessages(None, RetryPolicy(), clock=clock, sleep=clock.sleep, rand=upper)
    calls: list[int] = []

    def send() -> str:
        """Take 4 s and fail with a 429 without a hint.

        Raises:
            Exception: always.
        """
        calls.append(1)
        clock.now += 4.0
        raise status_error(429)

    with pytest.raises(anthropic.APIStatusError):
        messages.attempt(send)
    assert len(calls) == 2
    assert clock.sleeps == [6.0]


def test_the_deadline_stops_the_retries() -> None:
    """A wait that would end after the deadline is not started."""
    clock = FakeClock()
    policy = RetryPolicy(attempts=5, base=1.0, cap=8.0, deadline=2.5, max_retry_after=10.0)
    flaky = FlakyMessages([status_error(503)] * 3, FakeMessages())
    messages = RetryingMessages(flaky, policy, clock=clock, sleep=clock.sleep, rand=upper)
    with pytest.raises(anthropic.APIStatusError):
        messages.create(model="m")
    # 1 s is waited (1 <= 2.5); the next wait of 2 s would end at 3 s > 2.5.
    assert clock.sleeps == [1.0]


def test_the_deadline_covers_every_call_of_the_question() -> None:
    """Tool rounds are separate calls on one client; their waits add up against one deadline."""
    clock = FakeClock()
    policy = RetryPolicy(attempts=3, base=1.0, cap=8.0, deadline=1.5, max_retry_after=10.0)
    flaky = FlakyMessages([status_error(503)], FakeMessages(response("ok"), response("ok")))
    messages = RetryingMessages(flaky, policy, clock=clock, sleep=clock.sleep, rand=upper)
    messages.create(model="m")  # waits 1 s: 1 <= 1.5
    flaky.failures.append(status_error(503))  # the next call fails once too
    with pytest.raises(anthropic.APIStatusError):
        messages.create(model="m")  # would wait 1 s more: 2 > 1.5
    assert clock.sleeps == [1.0]


def test_next_delay_decides_without_a_client() -> None:
    """The decision itself."""
    assert next_delay(status_error(401), 0, 0.0, POLICY, FakeClock(), upper) is None
    assert next_delay(status_error(503), 0, 0.0, POLICY, FakeClock(), upper) == 1.0
    assert next_delay(status_error(503), 2, 0.0, POLICY, FakeClock(), upper) is None


def test_stream_open_is_retried() -> None:
    """The request that opens a stream is retried, and the stream then reads normally."""
    clock = FakeClock()
    messages, flaky = make([status_error(529)], clock)
    with messages.stream(model="m") as stream:
        assert stream.get_final_message().content[1].text == "ok"
        assert [event.type for event in stream][0] == "content_block_start"
    assert clock.sleeps == [1.0]
    assert flaky.behind.streams[0].closed


class BrokenStream(FakeStream):
    """A stream that opens fine and fails in the middle of the answer."""

    def __iter__(self) -> Any:
        """Fail on the first read.

        Raises:
            APIConnectionError: always.
        """
        raise anthropic.APIConnectionError(request=REQUEST)


class BreaksWhileReading(FakeMessages):
    """Hands out broken streams."""

    def stream(self, **kwargs: Any) -> BrokenStream:
        """Record the request and give a broken stream.

        Args:
            **kwargs: Messages API parameters.

        Returns:
            The stream.
        """
        return BrokenStream(self.create(**kwargs))


def test_a_failure_while_reading_is_not_retried() -> None:
    """Text may already be on screen; a retry would repeat it and bill twice."""
    clock = FakeClock()
    inner = BreaksWhileReading(response("ok"), response("ok"))
    messages = RetryingMessages(inner, POLICY, clock=clock, sleep=clock.sleep, rand=upper)
    with pytest.raises(anthropic.APIConnectionError):
        with messages.stream(model="m") as stream:
            list(stream)
    assert clock.sleeps == []
    assert len(inner.requests) == 1


def test_a_gone_browser_stops_the_retries() -> None:
    """on_retry raising ClientGone ends the loop before the wait."""
    clock = FakeClock()

    def browser_left(delay: float) -> None:
        """Pretend the ping failed.

        Args:
            delay: ignored.

        Raises:
            ClientGone: always.
        """
        raise ClientGone

    messages, flaky = make([status_error(503)] * 2, clock, on_retry=browser_left)
    with pytest.raises(ClientGone):
        messages.create(model="m")
    assert clock.sleeps == []
    assert flaky.enter_calls == 1


def test_the_browser_is_checked_again_after_the_wait() -> None:
    """A browser that leaves during a long wait is noticed before the next paid request."""
    clock = FakeClock()
    seen: list[float] = []

    def browser_leaves_while_waiting(delay: float) -> None:
        """Accept the notice before the wait, refuse the one after it.

        Args:
            delay: the wait before the sleep; 0.0 after it.

        Raises:
            ClientGone: on the notice after the sleep.
        """
        seen.append(delay)
        if len(seen) == 2:
            raise ClientGone

    messages, flaky = make([status_error(429)] * 2, clock, on_retry=browser_leaves_while_waiting)
    with pytest.raises(ClientGone):
        messages.create(model="m")
    assert seen == [6.0, 0.0]
    assert clock.sleeps == [6.0]
    assert flaky.enter_calls == 1


def test_the_retry_log_has_no_error_text(caplog: pytest.LogCaptureFixture) -> None:
    """Status and wait only: an error message can quote the request.

    Args:
        caplog: captured log records.
    """
    caplog.set_level(logging.INFO)
    messages, _ = make([LLMError("canary-secret", 503)], FakeClock())
    messages.create(model="m")
    assert "attempt=2 status=503 wait=1.0" in caplog.text
    assert "canary" not in caplog.text


def test_the_adapter_reports_status_and_retry_after() -> None:
    """ChatClient keeps what the policy needs from a 429."""

    def handler(request: httpx2.Request) -> httpx2.Response:
        """Answer 429 with a Retry-After.

        Args:
            request: ignored.

        Returns:
            The response.
        """
        return httpx2.Response(429, headers={"retry-after": "3"}, text="canary-body")

    transport = httpx2.MockTransport(handler)
    client = ChatClient("https://llm.test/v1", "k", http=httpx2.Client(transport=transport))
    with pytest.raises(LLMError) as caught:
        client.create(model="m", max_tokens=1, system="s", messages=[])
    assert (caught.value.status, caught.value.retry_after) == (429, 3.0)
    assert "canary" not in str(caught.value)


# The shape of a real free-tier 429 from Gemini (9 Dec 2026): a JSON array with one object,
# the hint in details[].retryDelay and no Retry-After header. The long texts are shortened.
GEMINI_429 = [
    {
        "error": {
            "code": 429,
            "message": "You exceeded your current quota. Please retry in 4.81438551s.",
            "status": "RESOURCE_EXHAUSTED",
            "details": [
                {"@type": "type.googleapis.com/google.rpc.Help", "links": []},
                {"@type": "type.googleapis.com/google.rpc.QuotaFailure", "violations": []},
                {"@type": "type.googleapis.com/google.rpc.RetryInfo", "retryDelay": "4s"},
            ],
        }
    }
]


def gemini_with(delay: Any) -> str:
    """Build a Gemini 429 body whose RetryInfo holds the given delay.

    Args:
        delay: the retryDelay value, of any type.

    Returns:
        The body text.
    """
    body = json.loads(json.dumps(GEMINI_429))
    body[0]["error"]["details"][2]["retryDelay"] = delay
    return json.dumps(body)


def test_the_real_gemini_body_gives_its_retry_delay() -> None:
    """The array form seen in practice, and the plain object form, both work."""
    assert parse_retry_delay(json.dumps(GEMINI_429)) == 4.0
    assert parse_retry_delay(json.dumps(GEMINI_429[0])) == 4.0
    assert parse_retry_delay(gemini_with("4.81438551s")) == pytest.approx(4.81438551)
    assert parse_retry_delay(gemini_with("0s")) == 0.0


@pytest.mark.parametrize(
    "delay",
    ["-1s", "4", "4m", "1e3s", "nans", "infs", " 4s", "4s ", "", 4, None, ["4s"], "٤s"],
)
def test_a_bad_retry_delay_is_ignored(delay: Any) -> None:
    """Only digits then "s" are believed; anything else leaves the backoff to us.

    Args:
        delay: a retryDelay that is not a plain Duration.
    """
    assert parse_retry_delay(gemini_with(delay)) is None


@pytest.mark.parametrize(
    "body",
    [
        "",
        "not json",
        "[]",
        "null",
        "[1, 2]",
        '{"error": "text"}',
        '{"error": {"details": "x"}}',
        '{"error": {"details": [1, null, "x"]}}',
        '{"error": {"details": [{"@type": "type.googleapis.com/google.rpc.Help"}]}}',
        "[" * 5000,
        '{"error": {"details": []}}' + " " * 70_000,
    ],
)
def test_a_body_that_is_not_a_google_error_gives_nothing(body: str) -> None:
    """Untrusted text never raises: it only yields no hint.

    Args:
        body: a response text of the wrong shape.
    """
    assert parse_retry_delay(body) is None


def adapter_for(reply: httpx2.Response) -> ChatClient:
    """Build a ChatClient whose endpoint always answers the same way.

    Args:
        reply: the response to give.

    Returns:
        The client.
    """
    transport = httpx2.MockTransport(lambda request: reply)
    return ChatClient("https://llm.test/v1", "k", http=httpx2.Client(transport=transport))


def test_the_adapter_reads_the_hint_from_a_gemini_429_body() -> None:
    """No header, a hint in the body: the policy gets 4 s, and the body is not kept."""
    reply = httpx2.Response(429, json=GEMINI_429)
    with pytest.raises(LLMError) as caught:
        adapter_for(reply).create(model="m", max_tokens=1, system="s", messages=[])
    # 4 s from the body plus the 1 s margin for Gemini cutting the delay to whole seconds.
    assert (caught.value.status, caught.value.retry_after) == (429, 5.0)
    assert "RESOURCE_EXHAUSTED" not in str(caught.value)
    assert transient(caught.value) == Transient(429, 5.0)


@pytest.mark.parametrize("digits", ["999999", "9999999", "9" * 400])
def test_a_huge_hint_is_huge_not_missing(digits: str) -> None:
    """However many digits, a hint above what we sleep gives up; it never gets the floor.

    Args:
        digits: the whole seconds of the hint.
    """
    hint = parse_retry_delay(gemini_with(digits + "s"))
    assert hint is not None
    assert hint > POLICY.max_retry_after
    error = LLMError("x", 429, hint)
    assert next_delay(error, 0, 0.0, POLICY, FakeClock(), lower) is None


def test_a_zero_hint_still_waits_the_margin() -> None:
    """Gemini writes "0s" for a wait under one second; waiting nothing would be early."""
    assert hinted_wait(gemini_with("0s")) == 1.0
    assert hinted_wait("not json") is None


def test_the_header_wins_over_the_body() -> None:
    """Retry-After is the standard; the body is only the fallback."""
    reply = httpx2.Response(429, json=GEMINI_429, headers={"retry-after": "7"})
    with pytest.raises(LLMError) as caught:
        adapter_for(reply).create(model="m", max_tokens=1, system="s", messages=[])
    assert caught.value.retry_after == 7.0


def test_only_a_429_body_is_searched_for_a_hint() -> None:
    """A 503 with the same body keeps the plain backoff."""
    reply = httpx2.Response(503, json=GEMINI_429)
    with pytest.raises(LLMError) as caught:
        adapter_for(reply).create(model="m", max_tokens=1, system="s", messages=[])
    assert caught.value.retry_after is None


def test_a_body_hint_replaces_the_floor() -> None:
    """With the 4 s hint the wait is max(jitter, 4), not the 5 s floor plus jitter."""
    error = LLMError("x", 429, 4.0)
    assert next_delay(error, 0, 0.0, POLICY, FakeClock(), lower) == 4.0
