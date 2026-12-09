// The assistant lives in the agent/ server, not in the Go API. The Vite proxy
// maps /agent/... to it, so the page still talks to one origin.
//
// The answer is a Server-Sent Events body: "data: {json}\n\n" frames. EventSource
// is not used because it can only GET, and this needs a POST body.

import { apiError } from "./client";

/** The events that change what is on screen. */
export type StreamEvent =
  { type: "text"; text: string } | { type: "reset" } | { type: "tool"; name: string; ok: boolean };

/** Every event of the protocol. "done" and "error" end the stream. */
export type ChatEvent = StreamEvent | { type: "done" } | { type: "error"; code: string };

/** The body ended without "done" or "error": the connection broke or the server died. */
export class StreamCutError extends Error {}

/** A frame that is not what the protocol allows. */
export class StreamProtocolError extends Error {}

/** The server said it cannot finish the answer. The code is a fixed word, never free text. */
export class ChatEventError extends Error {
  readonly code: string;

  /**
   * @param code - one of the codes in the protocol, such as "refused"
   */
  constructor(code: string) {
    super(code);
    this.code = code;
  }
}

/**
 * Cuts complete frames off the front of the text received so far.
 * @param buffer - everything received and not yet handled
 * @returns the complete frames, and the unfinished rest to keep for the next chunk
 */
export function splitFrames(buffer: string): { frames: string[]; rest: string } {
  const parts = buffer.split("\n\n");
  const rest = parts.pop() ?? "";
  return { frames: parts, rest };
}

/**
 * Reads one frame.
 * @param frame - the text between two blank lines
 * @returns the event, or null for a keepalive comment or a type this page does not know
 * @throws StreamProtocolError when a data line is not valid JSON or a known type is malformed
 */
export function parseFrame(frame: string): ChatEvent | null {
  const line = frame.split("\n").find((l) => l.startsWith("data: "));
  if (line === undefined) return null; // ": ping" comments carry no data
  let value: unknown;
  try {
    value = JSON.parse(line.slice("data: ".length));
  } catch {
    throw new StreamProtocolError("frame is not JSON");
  }
  return toEvent(value);
}

/**
 * Checks a parsed frame at runtime, because the types cannot.
 * @param value - any parsed JSON value
 * @returns the event, or null for an unknown type, so the server can add events later
 * @throws StreamProtocolError when a known type lacks its fields
 */
function toEvent(value: unknown): ChatEvent | null {
  if (typeof value !== "object" || value === null || !("type" in value)) {
    throw new StreamProtocolError("frame has no type");
  }
  switch (value.type) {
    case "text":
      return hasString(value, "text") ? { type: "text", text: value.text } : malformed();
    case "tool":
      return isToolEvent(value) ? { type: "tool", name: value.name, ok: value.ok } : malformed();
    case "error":
      return hasString(value, "code") ? { type: "error", code: value.code } : malformed();
    case "reset":
    case "done":
      return { type: value.type };
    default:
      return null;
  }
}

/**
 * @returns never: a known event type with missing fields is a protocol error
 * @throws StreamProtocolError always
 */
function malformed(): never {
  throw new StreamProtocolError("frame is malformed");
}

/**
 * @param value - an object
 * @param key - the member to look for
 * @returns true when value[key] is a string
 */
function hasString<K extends string>(value: object, key: K): value is Record<K, string> {
  return key in value && typeof (value as Record<K, unknown>)[key] === "string";
}

/**
 * @param value - an object whose type is "tool"
 * @returns true when it has a string name and a boolean ok
 */
function isToolEvent(value: object): value is { name: string; ok: boolean } {
  return hasString(value, "name") && "ok" in value && typeof value.ok === "boolean";
}

/**
 * Asks the assistant one question and reports the answer as it is written.
 * @param text - the question
 * @param signal - aborts the request and the stream when the caller no longer needs them
 * @param onEvent - called for each text, reset and tool event, in order
 * @returns resolves after the "done" event
 * @throws ApiError on a non-2xx status, ChatEventError on an "error" event,
 * StreamCutError when the stream ends with neither, StreamProtocolError on a bad frame,
 * TypeError when the server cannot be reached
 */
export async function streamChat(
  text: string,
  signal: AbortSignal,
  onEvent: (event: StreamEvent) => void,
): Promise<void> {
  const res = await fetch("/agent/chat", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ text }),
    signal,
  });
  if (!res.ok) throw await apiError(res);
  if (!res.body) throw new StreamCutError("no response body");
  // TextDecoderStream keeps a Thai character that is split between two chunks whole.
  await readFrames(res.body.pipeThrough(new TextDecoderStream()).getReader(), onEvent);
}

/**
 * Reads frames, then always cancels the reader.
 * @param reader - the decoded body
 * @param onEvent - called for each non-terminal event
 * @returns resolves on "done"
 * @throws like streamChat
 */
async function readFrames(reader: ReadableStreamDefaultReader<string>, onEvent: (event: StreamEvent) => void) {
  try {
    await readUntilTerminal(reader, onEvent);
  } finally {
    // Any exit, a protocol error or a throwing onEvent included, must close the
    // connection, or the server keeps generating (and billing) for nobody.
    reader.cancel().catch(ignoreCancelError);
  }
}

/**
 * Swallows the rejection of reader.cancel().
 * Why: a stream that already errored (Stop, abort, network drop) rejects cancel;
 * there is nothing left to close, and an unhandled rejection would be noise.
 */
function ignoreCancelError(): void {
  // Intentionally empty: see the doc comment.
}

/**
 * Reads chunks until a terminal event.
 * @param reader - the decoded body
 * @param onEvent - called for each non-terminal event
 * @returns resolves on "done"
 * @throws like streamChat
 */
async function readUntilTerminal(reader: ReadableStreamDefaultReader<string>, onEvent: (event: StreamEvent) => void) {
  let buffer = "";
  for (;;) {
    const { done, value } = await reader.read();
    if (done) throw new StreamCutError("stream ended early");
    const { frames, rest } = splitFrames(buffer + value);
    buffer = rest;
    if (handleFrames(frames, onEvent)) return;
  }
}

/**
 * @param frames - complete frames, in order
 * @param onEvent - called for each non-terminal event
 * @returns true when a "done" event was among them
 * @throws ChatEventError on an "error" event
 */
function handleFrames(frames: string[], onEvent: (event: StreamEvent) => void): boolean {
  for (const frame of frames) {
    const event = parseFrame(frame);
    if (event?.type === "done") return true;
    if (event?.type === "error") throw new ChatEventError(event.code);
    if (event) onEvent(event);
  }
  return false;
}
