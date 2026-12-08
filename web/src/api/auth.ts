// Mirrors api/openapi.yaml. TypeScript types disappear at runtime: they do NOT
// check what the server actually sends.

import { apiError, postJSON } from "./client";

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
