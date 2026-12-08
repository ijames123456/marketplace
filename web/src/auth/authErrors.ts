// Turns whatever a login, register or logout call threw into screen text.
// Pure functions: easy to test without rendering anything.
import { ApiError, type FieldProblem } from "../api/client";
import { errorMessage } from "../shared/errorMessage";
import type { Messages } from "../shared/messages";

/** The inputs that can show their own error. */
export type FormField = "email" | "password";

/** What a form shows after a failed submit. */
export interface FormProblem {
  message: string | null;
  fields: Partial<Record<FormField, string>>;
}

/** The login succeeded, but the browser did not keep the session cookie. */
export class CookieNotStoredError extends Error {}

/**
 * Explains a failed login.
 * @param err - what the login call threw
 * @param t - the messages of the current language
 * @returns one message that does not say which of email or password was wrong
 */
export function loginProblem(err: unknown, t: Messages): FormProblem {
  if (hasStatus(err, 401)) return formMessage(t.wrongCredentials);
  return formMessage(commonMessage(err, t));
}

/**
 * Explains a failed registration.
 * @param err - what the register call threw
 * @param t - the messages of the current language
 * @returns messages next to the fields on 409 and 422, otherwise one for the form
 */
export function registerProblem(err: unknown, t: Messages): FormProblem {
  if (hasStatus(err, 409)) return { message: null, fields: { email: t.emailTaken } };
  if (err instanceof ApiError && err.status === 422) return fieldMessages(err, t);
  return formMessage(commonMessage(err, t));
}

/**
 * Explains a failed logout.
 * @param err - what the logout call threw
 * @param t - the messages of the current language
 * @returns the message to show next to the logout button
 */
export function logoutMessage(err: unknown, t: Messages): string {
  return t.logoutFailed(commonMessage(err, t));
}

/**
 * @param err - any rejection value
 * @param status - the HTTP status to look for
 * @returns true when err is an ApiError with that status
 */
function hasStatus(err: unknown, status: number): boolean {
  return err instanceof ApiError && err.status === status;
}

/**
 * @param message - the text for the whole form
 * @returns a FormProblem with no field errors
 */
function formMessage(message: string): FormProblem {
  return { message, fields: {} };
}

/**
 * Places the entries of a 422 next to their inputs.
 * @param err - the 422 error
 * @param t - the messages of the current language
 * @returns the field messages; entries for unknown fields go to the form message
 */
function fieldMessages(err: ApiError, t: Messages): FormProblem {
  if (err.fields.length === 0) return formMessage(commonMessage(err, t));
  const fieldText: Record<FormField, string> = { email: t.emailInvalid, password: t.passwordInvalid };
  const known = err.fields.filter(isFormField);
  const others = err.fields.filter((p) => !isFormField(p)).map((p) => p.message);
  const fields = Object.fromEntries(known.map((p) => [p.field, fieldText[p.field]]));
  return { message: others.join(", ") || null, fields };
}

/**
 * @param problem - one entry of a 422
 * @returns true when the entry belongs to an input on the form
 */
function isFormField(problem: FieldProblem): problem is FieldProblem & { field: FormField } {
  return problem.field === "email" || problem.field === "password";
}

/**
 * The text for failures that mean the same on every call.
 * @param err - any rejection value
 * @param t - the messages of the current language
 * @returns the message
 */
function commonMessage(err: unknown, t: Messages): string {
  if (err instanceof CookieNotStoredError) return t.cookieNotStored;
  if (err instanceof ApiError) return statusMessage(err, t);
  // fetch rejects with a TypeError when the server cannot be reached at all.
  if (err instanceof TypeError) return t.unreachable;
  return errorMessage(err);
}

/**
 * @param err - a non-2xx answer
 * @param t - the messages of the current language
 * @returns the message for its status
 */
function statusMessage(err: ApiError, t: Messages): string {
  if (err.status === 403) return t.forbidden;
  if (err.status === 413) return t.tooLarge;
  if (err.status >= 500) return t.serverError;
  return t.sendFailed(err.message); // 400, 415: a bug on our side
}
