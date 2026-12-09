// Turns what the chat threw, and the tool notes, into screen text.
import { ApiError } from "../api/client";
import { ChatEventError, StreamCutError, StreamProtocolError } from "../api/chat";
import { errorMessage } from "../shared/errorMessage";
import type { Messages } from "../shared/messages";

/**
 * Explains a failed question.
 * @param err - what streamChat threw, or the error of an "error" event
 * @param t - the messages of the current language
 * @param secondsLeft - what is left of the Retry-After wait, counted down by the page;
 * when omitted, the number the server sent is shown
 * @returns the message to show next to the partial answer
 */
export function chatErrorMessage(err: unknown, t: Messages, secondsLeft?: number): string {
  if (err instanceof ChatEventError) return codeMessage(err.code, t);
  if (err instanceof ApiError) return statusMessage(err, t, secondsLeft);
  if (err instanceof StreamCutError || err instanceof StreamProtocolError) return t.streamCut;
  // fetch rejects with a TypeError when the server cannot be reached at all.
  if (err instanceof TypeError) return t.unreachable;
  return errorMessage(err);
}

/**
 * @param code - the code of an "error" event
 * @param t - the messages of the current language
 * @returns its message; a code this page does not know is shown as a generic failure
 */
function codeMessage(code: string, t: Messages): string {
  const known: Record<string, string> = t.chatErrors;
  // hasOwn: "constructor" and the like must not find something on the prototype.
  return (Object.hasOwn(known, code) ? known[code] : undefined) ?? t.chatErrors.internal;
}

/**
 * @param err - a non-2xx answer of /agent/chat
 * @param t - the messages of the current language
 * @param secondsLeft - see chatErrorMessage
 * @returns the message for its status
 */
function statusMessage(err: ApiError, t: Messages, secondsLeft?: number): string {
  if (err.status === 401) return t.sessionExpired;
  if (err.status === 403) return t.forbidden;
  // A 429 with Retry-After is the rate limit; without it, "one question at a time".
  if (err.status === 429) return rateLimitMessage(err, t, secondsLeft);
  if (err.status === 503) return t.assistantBusy;
  // 502 and 500 from the proxy: the agent server is not running.
  if (err.status >= 500) return t.assistantUnavailable;
  return t.sendFailed(err.message); // 400, 413, 415: a bug on our side
}

/**
 * @param err - a 429 answer
 * @param t - the messages of the current language
 * @param secondsLeft - see chatErrorMessage
 * @returns the wait, the end of the wait, or the old one-at-a-time message
 */
function rateLimitMessage(err: ApiError, t: Messages, secondsLeft?: number): string {
  if (err.retryAfter === null) return t.chatOneAtATime;
  const left = secondsLeft ?? err.retryAfter;
  return left > 0 ? t.chatRateLimited(left) : t.chatRateLimitOver;
}

/**
 * Describes one tool call in a few words.
 * @param name - the tool name from the server; unknown names get a generic label
 * @param ok - whether the call worked
 * @param t - the messages of the current language
 * @returns for example "ค้นสินค้า" or "ค้นสินค้าไม่สำเร็จ"
 */
export function toolNote(name: string, ok: boolean, t: Messages): string {
  const labels: Record<string, string> = t.toolNames;
  const label = (Object.hasOwn(labels, name) ? labels[name] : undefined) ?? t.toolNames.unknown;
  return ok ? label : t.toolFailed(label);
}
