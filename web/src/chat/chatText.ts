// Turns what the chat threw, and the tool notes, into screen text.
import { ApiError } from "../api/client";
import { ChatEventError, StreamCutError, StreamProtocolError } from "../api/chat";
import { errorMessage } from "../shared/errorMessage";
import type { Messages } from "../shared/messages";

/**
 * Explains a failed question.
 * @param err - what streamChat threw, or the error of an "error" event
 * @param t - the messages of the current language
 * @returns the message to show next to the partial answer
 */
export function chatErrorMessage(err: unknown, t: Messages): string {
  if (err instanceof ChatEventError) return codeMessage(err.code, t);
  if (err instanceof ApiError) return statusMessage(err, t);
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
 * @returns the message for its status
 */
function statusMessage(err: ApiError, t: Messages): string {
  if (err.status === 401) return t.sessionExpired;
  if (err.status === 403) return t.forbidden;
  if (err.status === 429) return t.chatOneAtATime;
  if (err.status === 503) return t.assistantBusy;
  // 502 and 500 from the proxy: the agent server is not running.
  if (err.status >= 500) return t.assistantUnavailable;
  return t.sendFailed(err.message); // 400, 413, 415: a bug on our side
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
