import { expect, test, vi, afterEach } from "vitest";
import {
  ChatEventError,
  parseFrame,
  splitFrames,
  StreamCutError,
  StreamProtocolError,
  streamChat,
  type StreamEvent,
} from "../../src/api/chat";
import { ApiError } from "../../src/api/client";
import { streamReply } from "../test-utils";

afterEach(() => vi.unstubAllGlobals());

/**
 * Makes the next fetch answer with a prepared Response.
 * @param res - what fetch resolves with
 */
const stubResponse = (res: Response) => vi.stubGlobal("fetch", async () => res);

/**
 * Runs streamChat and collects what it reports.
 * @returns the events, and the promise of the call
 */
function collect() {
  const events: StreamEvent[] = [];
  const done = streamChat("x", new AbortController().signal, (event) => events.push(event));
  return { events, done };
}

test("splitFrames keeps an unfinished frame for the next chunk", () => {
  expect(splitFrames('data: {"a":1}\n\ndata: {"b"')).toEqual({ frames: ['data: {"a":1}'], rest: 'data: {"b"' });
  expect(splitFrames("")).toEqual({ frames: [], rest: "" });
});

test("parseFrame ignores comments and unknown types", () => {
  expect(parseFrame(": ping")).toBeNull();
  expect(parseFrame('data: {"type":"from-the-future"}')).toBeNull();
  expect(parseFrame('data: {"type":"text","text":"สวัสดี"}')).toEqual({ type: "text", text: "สวัสดี" });
});

test.each([
  "data: not json",
  "data: 5",
  'data: {"type":"text"}',
  'data: {"type":"text","text":1}',
  'data: {"type":"tool","name":"x"}',
  'data: {"type":"error"}',
])("parseFrame fails closed on %s", (frame) => {
  expect(() => parseFrame(frame)).toThrow(StreamProtocolError);
});

test("events arrive in order and the call ends on done", async () => {
  stubResponse(
    streamReply([
      'data: {"type":"tool","name":"search_products","ok":true}',
      ": ping",
      'data: {"type":"text","text":"a"}',
      'data: {"type":"done"}',
    ]),
  );
  const { events, done } = collect();
  await done;
  expect(events).toEqual([
    { type: "tool", name: "search_products", ok: true },
    { type: "text", text: "a" },
  ]);
});

test("a Thai character split between two chunks stays whole", async () => {
  const bytes = new TextEncoder().encode('data: {"type":"text","text":"หู"}\n\ndata: {"type":"done"}\n\n');
  const cut = bytes.indexOf(0xb9) + 1; // inside the 3 bytes of "ห"
  stubResponse(
    new Response(
      new ReadableStream({
        start(controller) {
          controller.enqueue(bytes.slice(0, cut));
          controller.enqueue(bytes.slice(cut));
          controller.close();
        },
      }),
    ),
  );
  const { events, done } = collect();
  await done;
  expect(events).toEqual([{ type: "text", text: "หู" }]);
});

test("an error event ends the call with its code", async () => {
  stubResponse(streamReply(['data: {"type":"text","text":"a"}', 'data: {"type":"error","code":"refused"}']));
  const { events, done } = collect();
  await expect(done).rejects.toMatchObject({ code: "refused" });
  await expect(done).rejects.toBeInstanceOf(ChatEventError);
  expect(events).toEqual([{ type: "text", text: "a" }]);
});

test("a body that ends without done is a cut stream", async () => {
  stubResponse(streamReply(['data: {"type":"text","text":"a"}']));
  await expect(collect().done).rejects.toBeInstanceOf(StreamCutError);
});

test("a malformed frame mid-stream cancels the stream", async () => {
  const cancel = vi.fn();
  const body = new ReadableStream<Uint8Array>({
    start(controller) {
      controller.enqueue(new TextEncoder().encode('data: {"type":"text"}\n\n'));
    },
    cancel,
  });
  stubResponse(new Response(body, { status: 200 }));
  await expect(collect().done).rejects.toBeInstanceOf(StreamProtocolError);
  await vi.waitFor(() => expect(cancel).toHaveBeenCalled());
});

test("a body that errors mid-read rejects with that error and leaves no unhandled rejection", async () => {
  const unhandled = vi.fn();
  process.on("unhandledRejection", unhandled);
  const boom = new Error("network drop");
  const body = new ReadableStream<Uint8Array>({
    pull() {
      throw boom;
    },
  });
  stubResponse(new Response(body, { status: 200 }));
  await expect(collect().done).rejects.toBe(boom);
  // Unhandled rejections surface on a later tick, so wait one before checking.
  await new Promise((resolve) => setTimeout(resolve, 10));
  process.off("unhandledRejection", unhandled);
  expect(unhandled).not.toHaveBeenCalled();
});

test("a non-2xx answer becomes an ApiError", async () => {
  stubResponse(new Response(JSON.stringify({ detail: "log in first" }), { status: 401 }));
  await expect(collect().done).rejects.toMatchObject({ status: 401, message: "log in first" });
  stubResponse(new Response("bad gateway", { status: 502 }));
  await expect(collect().done).rejects.toBeInstanceOf(ApiError);
});
