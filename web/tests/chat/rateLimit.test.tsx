import { act, cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { parseRetryAfter } from "../../src/api/client";
import { setLocale } from "../../src/shared/preferences";
import { renderApp, reply, stubFetch } from "../test-utils";

afterEach(() => {
  cleanup();
  setLocale("th");
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

/** Answers GET /me as a logged-in user. */
const alice = () => reply({ id: "u1", email: "alice@example.com" });

/** A 429 that carries a Retry-After header, as the rate limit sends it. */
const rateLimited = (retryAfter: string) =>
  new Response(JSON.stringify({ detail: "too many questions" }), {
    status: 429,
    headers: { "Retry-After": retryAfter },
  });

/**
 * Types a question and sends it.
 * @param text - the question
 */
function ask(text = "หาหูฟัง") {
  fireEvent.change(screen.getByLabelText("ถามหาสินค้า"), { target: { value: text } });
  fireEvent.click(screen.getByRole("button", { name: "ถาม" }));
}

/**
 * @param name - the accessible name of a button
 * @returns whether that button is disabled
 */
function isDisabled(name: string): boolean {
  return (screen.getByRole("button", { name }) as HTMLButtonElement).disabled;
}

test("a rate limit shows the wait, counts down, and holds the buttons", async () => {
  stubFetch(() => rateLimited("3"), alice);
  renderApp("/chat");
  await screen.findByLabelText("ถามหาสินค้า");
  // Only the interval and the clock: testing-library's waitFor still needs the real setTimeout.
  vi.useFakeTimers({ toFake: ["setInterval", "clearInterval", "Date"] });
  ask();
  expect((await screen.findByRole("alert")).textContent).toContain("อีก 3 วินาที");
  expect(isDisabled("ถาม")).toBe(true);
  expect(isDisabled("ลองใหม่")).toBe(true);

  // The "3" above comes from the first render, which can be seen before the countdown's effect
  // has started its interval: React runs a passive effect as its own scheduled task, and this
  // test can get ahead of that task on a slow machine. It then moved the clock first, so the
  // interval began after the move, never ticked, and the text stayed "3". Wait for the one
  // fake timer (the interval) to exist before moving the clock. vi.waitFor, not testing-library's
  // waitFor: that one starts a setInterval of its own, which is faked here and would count too.
  await vi.waitFor(() => expect(vi.getTimerCount()).toBe(1));
  await act(async () => {
    vi.advanceTimersByTime(1000);
  });
  expect(screen.getByRole("alert").textContent).toContain("อีก 2 วินาที");

  await act(async () => {
    vi.advanceTimersByTime(2000);
  });
  expect(screen.getByRole("alert").textContent).toContain("ถามใหม่ได้แล้ว");
  expect(isDisabled("ถาม")).toBe(false);
  expect(isDisabled("ลองใหม่")).toBe(false);
});

test.each(["", "abc", "-1", "1.5", "Wed, 21 Oct 2026 07:28:00 GMT"])(
  "an unusable Retry-After %j means unknown",
  async (value) => {
    stubFetch(() => rateLimited(value), alice);
    renderApp("/chat");
    await screen.findByLabelText("ถามหาสินค้า");
    ask();
    // Unknown wait: the old message, and nothing is held.
    expect((await screen.findByRole("alert")).textContent).toContain("คำถามก่อนหน้าของคุณ");
    expect(isDisabled("ลองใหม่")).toBe(false);
  },
);

test.each([
  ["3", 3],
  [" 12 ", 12],
  ["0", 0],
  [null, null],
  ["-1", null],
  ["abc", null],
  ["1.5", null],
])("parseRetryAfter(%j)", (value, seconds) => {
  expect(parseRetryAfter(value)).toBe(seconds);
});
