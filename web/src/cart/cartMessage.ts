// Turns whatever a cart call threw into screen text.
import { ApiError } from "../api/client";
import { errorMessage } from "../shared/errorMessage";
import type { Messages } from "../shared/messages";

/**
 * @param err - what a cart call threw
 * @param t - the messages of the current language
 * @returns the message to show
 */
export function cartMessage(err: unknown, t: Messages): string {
  // fetch rejects with a TypeError when the server cannot be reached at all.
  if (err instanceof TypeError) return t.unreachable;
  if (!(err instanceof ApiError)) return errorMessage(err);
  // Match the detail, not only 409: a conflict can have more than one cause.
  if (err.status === 409 && err.message === "not enough stock") return t.notEnoughStock;
  if (err.status === 409 && err.message === "cart is full") return t.cartFull;
  if (err.status === 401) return t.sessionExpired;
  if (err.status === 403) return t.forbidden;
  if (err.status === 404) return t.productNotFound;
  if (err.status >= 500) return t.serverError;
  return t.sendFailed(err.message);
}
