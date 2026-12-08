// Mirrors api/openapi.yaml. TypeScript types disappear at runtime: they do NOT
// check what the server actually sends.
export interface Product {
  id: string;
  name: string;
  description: string;
  price_satang: number;
  stock: number;
  in_stock: boolean;
}

// One page of GET /products. next_cursor is null on the last page.
export interface ProductPage {
  items: Product[];
  next_cursor: string | null;
}

// What useProducts asks for; cursor null = first page.
export interface SearchQuery {
  q: string;
  inStock: boolean;
  cursor: string | null;
}

/**
 * Fetches one page of products.
 * @param query - search text, in-stock filter and cursor; empty values are not sent
 * @param signal - aborts the request when the caller no longer needs it
 * @returns the page as the server sent it
 * @throws ApiError on any non-2xx status
 */
export async function fetchProducts(query: SearchQuery, signal: AbortSignal): Promise<ProductPage> {
  const params = new URLSearchParams(); // escapes &, #, Thai text and so on
  if (query.q) params.set("q", query.q);
  if (query.inStock) params.set("in_stock", "true");
  if (query.cursor) params.set("cursor", query.cursor); // opaque: send back as received

  const res = await fetch(`/api/products?${params}`, { signal });
  // fetch only rejects on network failure; 4xx and 5xx arrive here.
  if (!res.ok) throw await apiError(res);
  return (await res.json()) as ProductPage;
}

/**
 * Fetches one product by ID.
 * null means "no such product": an expected answer, not a failure to retry.
 * @param id - the product ID, taken from the URL
 * @param signal - aborts the request when the caller no longer needs it
 * @returns the product, or null on 404
 * @throws ApiError on any other non-2xx status
 */
export async function fetchProduct(id: string, signal: AbortSignal): Promise<Product | null> {
  // The id comes from the address bar: encode it so "/" or "?" cannot change the path.
  const res = await fetch(`/api/products/${encodeURIComponent(id)}`, { signal });
  if (res.status === 404) return null;
  if (!res.ok) throw await apiError(res);
  return (await res.json()) as Product;
}

/**
 * The logged-in person. The session token is NOT here: it lives only in an
 * HttpOnly cookie that the browser sends by itself and JavaScript cannot read.
 */
export interface User {
  id: string;
  email: string;
}

/** The body of POST /users and POST /sessions. */
export interface Credentials {
  email: string;
  password: string;
}

/** One entry of the "errors" member of a 422 Problem. */
export interface FieldProblem {
  field: string;
  message: string;
}

/** A non-2xx answer. The status decides what the UI says about it. */
export class ApiError extends Error {
  readonly status: number;
  readonly fields: FieldProblem[];

  /**
   * @param status - the HTTP status
   * @param message - the Problem "detail", or a generic message
   * @param fields - the per-field problems; empty when there are none
   */
  constructor(status: number, message: string, fields: FieldProblem[]) {
    super(message);
    this.status = status;
    this.fields = fields;
  }
}

// No "credentials" option anywhere: fetch already sends cookies to its own
// origin, and the Vite proxy makes the API the same origin as the page.

/**
 * Asks who is logged in.
 * @param signal - aborts the request when the caller no longer needs it
 * @returns the user, or null on 401: "nobody" is an expected answer, not a failure
 * @throws ApiError on any other non-2xx status
 */
export async function fetchMe(signal?: AbortSignal): Promise<User | null> {
  const res = await fetch("/api/me", { signal });
  if (res.status === 401) return null;
  if (!res.ok) throw await apiError(res);
  return (await res.json()) as User;
}

/**
 * Creates an account. It does not log in.
 * @param credentials - sent as typed; the server trims and lower-cases the email
 * @returns the new user
 * @throws ApiError on any non-2xx status (409 taken email, 422 invalid fields)
 */
export async function registerUser(credentials: Credentials): Promise<User> {
  const res = await postJSON("/api/users", credentials);
  if (!res.ok) throw await apiError(res);
  return (await res.json()) as User;
}

/**
 * Logs in. On success the response sets the session cookie.
 * @param credentials - the email and password
 * @returns resolves with no value; the user comes from fetchMe
 * @throws ApiError on any non-2xx status (401 wrong email or password)
 */
export async function createSession(credentials: Credentials): Promise<void> {
  const res = await postJSON("/api/sessions", credentials);
  if (!res.ok) throw await apiError(res);
}

/**
 * Logs out. The server deletes the session and expires the cookie.
 * @returns resolves with no value
 * @throws ApiError on any non-2xx status
 */
export async function deleteSession(): Promise<void> {
  const res = await fetch("/api/sessions/current", { method: "DELETE" });
  if (!res.ok) throw await apiError(res);
}

/**
 * Sends a JSON POST.
 * @param path - the URL to post to
 * @param body - the value to serialize
 * @returns the response, whatever its status
 */
function postJSON(path: string, body: unknown): Promise<Response> {
  // Without this header the API answers 415.
  const headers = { "Content-Type": "application/json" };
  return fetch(path, { method: "POST", headers, body: JSON.stringify(body) });
}

/**
 * Builds the error for a failed response.
 * The API answers errors as Problem Details, but a proxy in between may not.
 * @param res - the non-2xx response; its body is consumed
 * @returns an ApiError with the "detail" text, or a generic message with the status
 */
async function apiError(res: Response): Promise<ApiError> {
  const body = await readJSON(res);
  const message = detailOf(body) ?? `request failed (HTTP ${res.status})`;
  return new ApiError(res.status, message, fieldsOf(body));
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
