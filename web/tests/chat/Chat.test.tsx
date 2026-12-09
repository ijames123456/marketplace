import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { applyEvent, failed, idleState, startState } from "../../src/chat/chatState";
import { ChatEventError } from "../../src/api/chat";
import { setLocale } from "../../src/shared/preferences";
import { renderApp, reply, streamReply, stubFetch } from "../test-utils";

afterEach(() => {
  cleanup();
  setLocale("th");
  vi.unstubAllGlobals();
});

/** Answers GET /me as a logged-in user. */
const alice = () => reply({ id: "u1", email: "alice@example.com" });

/**
 * Types a question and sends it.
 * @param text - the question
 */
function ask(text = "หาหูฟัง") {
  fireEvent.change(screen.getByLabelText("ถามหาสินค้า"), { target: { value: text } });
  fireEvent.click(screen.getByRole("button", { name: "ถาม" }));
}

const text = (t: string) => `data: ${JSON.stringify({ type: "text", text: t })}`;
const done = 'data: {"type":"done"}';

test("a visitor is asked to log in and nothing is sent", async () => {
  const mock = stubFetch(() => streamReply([done]));
  renderApp("/chat");
  await screen.findByRole("link", { name: "เข้าสู่ระบบเพื่อคุยกับผู้ช่วย" });
  expect(mock).not.toHaveBeenCalled();
});

test("the answer grows while the stream is open", async () => {
  let release!: () => void;
  const hold = new Promise<void>((resolve) => (release = resolve));
  const mock = stubFetch(() => streamReply([text("เจอ"), text("หูฟัง")], { after: [done], hold }), alice);
  renderApp("/chat");
  await screen.findByLabelText("ถามหาสินค้า");
  ask();

  expect(await screen.findByText("เจอหูฟัง")).toBeTruthy(); // partial: the stream is still open
  expect(screen.getByRole("button", { name: "หยุด" })).toBeTruthy();
  const [url, init] = mock.mock.calls[0] ?? [];
  expect([url, init?.method, init?.body]).toEqual(["/agent/chat", "POST", JSON.stringify({ text: "หาหูฟัง" })]);

  await act(async () => release());
  await waitFor(() => expect(screen.queryByRole("button", { name: "หยุด" })).toBeNull());
  expect(screen.getByText("เจอหูฟัง")).toBeTruthy();
});

test("a failed tool shows a note and the answer still completes", async () => {
  stubFetch(
    () => streamReply(['data: {"type":"tool","name":"search_products","ok":false}', text("ค้นไม่ได้"), done]),
    alice,
  );
  renderApp("/chat");
  await screen.findByLabelText("ถามหาสินค้า");
  ask();
  expect(await screen.findByText("ค้นสินค้าไม่สำเร็จ")).toBeTruthy();
  expect(await screen.findByText("ค้นไม่ได้")).toBeTruthy();
  expect(screen.queryByRole("alert")).toBeNull();
});

test("an error keeps the partial answer, and retry asks the same question", async () => {
  const mock = stubFetch(() => streamReply([text("ครึ่งคำตอบ"), 'data: {"type":"error","code":"model_error"}']), alice);
  renderApp("/chat");
  await screen.findByLabelText("ถามหาสินค้า");
  ask("หาแป้นพิมพ์");
  expect((await screen.findByRole("alert")).textContent).toContain("เชื่อมต่อโมเดลไม่ได้");
  expect(screen.getByText("ครึ่งคำตอบ")).toBeTruthy();

  fireEvent.click(screen.getByText("ลองใหม่"));
  await waitFor(() => expect(mock).toHaveBeenCalledTimes(2));
  expect(mock.mock.calls[1]?.[1]?.body).toBe(JSON.stringify({ text: "หาแป้นพิมพ์" }));
});

test("stop aborts the request", async () => {
  const mock = stubFetch(() => streamReply([text("a")], { hold: new Promise(() => {}) }), alice);
  renderApp("/chat");
  await screen.findByLabelText("ถามหาสินค้า");
  ask();
  fireEvent.click(await screen.findByRole("button", { name: "หยุด" }));
  expect(mock.mock.calls[0]?.[1]?.signal?.aborted).toBe(true);
  expect(await screen.findByText("หยุดคำตอบแล้ว")).toBeTruthy();
  expect(screen.queryByRole("alert")).toBeNull();
});

test("leaving the page aborts the request", async () => {
  const mock = stubFetch(() => streamReply([text("a")], { hold: new Promise(() => {}) }), alice);
  const view = renderApp("/chat");
  await screen.findByLabelText("ถามหาสินค้า");
  ask();
  await screen.findByRole("button", { name: "หยุด" });
  view.unmount();
  expect(mock.mock.calls[0]?.[1]?.signal?.aborted).toBe(true);
});

test.each([
  [reply({ detail: "busy" }, 503), "ผู้ช่วยกำลังตอบคนอื่นอยู่"],
  [reply({ detail: "one question at a time" }, 429), "คำถามก่อนหน้าของคุณ"],
  [reply({ detail: "log in first" }, 401), "เซสชันหมดอายุ"],
  [new Response("bad gateway", { status: 502 }), "ผู้ช่วยยังไม่พร้อมใช้งาน"],
])("a refused request says why", async (res, message) => {
  stubFetch(() => res, alice);
  renderApp("/chat");
  await screen.findByLabelText("ถามหาสินค้า");
  ask();
  expect((await screen.findByRole("alert")).textContent).toContain(message);
});

test("an unreachable server is reported", async () => {
  stubFetch(() => Promise.reject(new TypeError("Failed to fetch")), alice);
  renderApp("/chat");
  await screen.findByLabelText("ถามหาสินค้า");
  ask();
  expect((await screen.findByRole("alert")).textContent).toContain("เชื่อมต่อเซิร์ฟเวอร์ไม่ได้");
});

test("markup in the answer is shown as text", async () => {
  stubFetch(() => streamReply([text("<img src=x onerror=alert(1)>"), done]), alice);
  const view = renderApp("/chat");
  await screen.findByLabelText("ถามหาสินค้า");
  ask();
  expect(await screen.findByText("<img src=x onerror=alert(1)>")).toBeTruthy();
  expect(view.container.querySelector("img")).toBeNull();
});

test("the page follows the language", async () => {
  setLocale("en");
  stubFetch(() => streamReply([done]), alice);
  renderApp("/chat");
  expect(await screen.findByLabelText("Ask about products")).toBeTruthy();
  expect(screen.getByRole("button", { name: "Ask" })).toBeTruthy();
});

test("reset clears the answer, and a refusal clears it too", () => {
  const shown = applyEvent(startState("q"), { type: "text", text: "old" });
  expect(applyEvent(shown, { type: "reset" }).answer).toBe("");
  expect(failed(shown, new ChatEventError("refused")).answer).toBe("");
  expect(failed(shown, new ChatEventError("model_error")).answer).toBe("old");
  expect(failed(idleState, new Error("x")).status).toBe("error");
});
