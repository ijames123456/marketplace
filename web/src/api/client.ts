// No "credentials" option anywhere: fetch already sends cookies to its own
// origin, and the Vite proxy makes the API the same origin as the page.

/** One entry of the "errors" member of a 422 Problem. */
export interface FieldProblem {
  field: string;
  message: string;
}

/** A non-2xx answer. The status decides what the UI says about it. */
export class ApiError extends Error {
  readonly status: number;
  readonly fields: FieldProblem[];
  /** Whole seconds from the Retry-After header; null when it is missing or not a plain number. */
  readonly retryAfter: number | null;

  /**
   * @param status - the HTTP status
   * @param message - the Problem "detail", or a generic message
   * @param fields - the per-field problems; empty when there are none
   * @param retryAfter - seconds to wait before asking again, when the server said so
   */
  constructor(status: number, message: string, fields: FieldProblem[], retryAfter: number | null = null) {
    super(message);
    this.status = status;
    this.fields = fields;
    this.retryAfter = retryAfter;
  }
}

/**
 * Reads a Retry-After header.
 * @param value - the header text, or null when the response has none
 * @returns whole seconds, or null for anything else. An HTTP date is not parsed: it would need
 * a trusted clock, and a wrong guess would let the shopper ask too early or wait too long.
 */
export function parseRetryAfter(value: string | null): number | null {
  if (value === null || !/^\d{1,6}$/.test(value.trim())) return null;
  return Number(value.trim());
}

/**
 * Sends a JSON body.
 * @param method - "POST" or "PUT"
 * @param path - the URL to send to
 * @param body - the value to serialize
 * @returns the response, whatever its status
 */
export function sendJSON(method: "POST" | "PUT", path: string, body: unknown): Promise<Response> {
  // Without this header the API answers 415.
  const headers = { "Content-Type": "application/json" };
  return fetch(path, { method, headers, body: JSON.stringify(body) });
}

/**
 * Sends a JSON POST.
 * @param path - the URL to post to
 * @param body - the value to serialize
 * @returns the response, whatever its status
 */
export function postJSON(path: string, body: unknown): Promise<Response> {
  return sendJSON("POST", path, body);
}

/**
 * Builds the error for a failed response.
 * The API answers errors as Problem Details, but a proxy in between may not.
 * @param res - the non-2xx response; its body is consumed
 * @returns an ApiError with the "detail" text, or a generic message with the status
 */
export async function apiError(res: Response): Promise<ApiError> {
  const body = await readJSON(res);
  const message = detailOf(body) ?? `request failed (HTTP ${res.status})`;
  return new ApiError(res.status, message, fieldsOf(body), parseRetryAfter(res.headers.get("Retry-After")));
}

/**
 * Reads the body of res as JSON.
 * @param res - the response whose body is read
 * @returns the parsed value, or null when the body is not JSON
 */
async function readJSON(res: Response): Promise<unknown> {
  try {
    return await res.json();
  } catch {
    return null; // not JSON: the caller falls back to a generic message
  }
}

/**
 * Picks the Problem Details "detail" member out of a parsed body.
 * @param body - any parsed JSON value
 * @returns body.detail when it is a string (even ""), otherwise null
 */
function detailOf(body: unknown): string | null {
  if (typeof body === "object" && body !== null && "detail" in body && typeof body.detail === "string") {
    return body.detail;
  }
  return null;
}

/**
 * Picks the per-field problems out of a parsed body.
 * @param body - any parsed JSON value
 * @returns the well-formed entries of body.errors; empty when there are none
 */
function fieldsOf(body: unknown): FieldProblem[] {
  if (typeof body !== "object" || body === null || !("errors" in body) || !Array.isArray(body.errors)) return [];
  return body.errors.filter(isFieldProblem);
}

/**
 * Checks one entry of "errors" at runtime, because the types cannot.
 * @param value - any parsed JSON value
 * @returns true when value has a string field and a string message
 */
function isFieldProblem(value: unknown): value is FieldProblem {
  if (typeof value !== "object" || value === null) return false;
  return "field" in value && typeof value.field === "string" && "message" in value && typeof value.message === "string";
}
