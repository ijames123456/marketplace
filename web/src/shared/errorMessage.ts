import { ApiError } from "../api/client";
import type { Messages } from "./messages";

/**
 * Turns anything thrown into text for the screen.
 * @param err - the rejection value; not always an Error in JavaScript
 * @returns err.message for an Error, otherwise String(err)
 */
export function errorMessage(err: unknown): string {
  // Only a non-Error object would print as [object Object]; the API client throws none.
  return err instanceof Error ? err.message : String(err); // NOSONAR S6551
}

/**
 * Explains a failed load in the current language where the app knows how.
 * @param err - what the request threw
 * @param t - the messages of the current language
 * @returns the translated text, or else the server's own text
 */
export function loadMessage(err: unknown, t: Messages): string {
  // fetch rejects with a TypeError when the server cannot be reached at all.
  if (err instanceof TypeError) return t.unreachable;
  if (err instanceof ApiError && err.status >= 500) return t.serverError;
  return errorMessage(err);
}
