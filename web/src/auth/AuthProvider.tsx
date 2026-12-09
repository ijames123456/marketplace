// Who is logged in, shared with every component. Vue would use provide/inject
// or a Pinia store; React's built-in way is a context.
import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { unlessAborted } from "../shared/abortable";
import { createSession, deleteSession, fetchMe, type Credentials, type User } from "../api/auth";
import { CookieNotStoredError } from "./authErrors";

// Not called "Session": in CONTEXT.md a Session is the server's login record.
// One union instead of several values: "a user and an error" cannot happen.
export type AuthState =
  { status: "loading" } | { status: "anonymous" } | { status: "user"; user: User } | { status: "error" };

interface Auth {
  state: AuthState;
  logIn: (credentials: Credentials) => Promise<void>;
  logOut: () => Promise<void>;
  retry: () => void;
}

const AuthContext = createContext<Auth | null>(null);

/**
 * Loads the current user once and offers log in and log out to its children.
 * Nothing is saved in Web Storage: after a reload GET /me asks the server again.
 * @param props.children - the part of the app that needs the user
 * @returns the context provider
 */
export function AuthProvider({ children }: Readonly<{ children: ReactNode }>) {
  const [state, setState] = useState<AuthState>({ status: "loading" });
  const [attempt, setAttempt] = useState(0); // changing it runs the effect again

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    // Only a state that is still waiting takes the answer: a newer fact wins.
    const settle = unlessAborted(signal, (next: AuthState) =>
      setState((old) => (old.status === "loading" ? next : old)),
    );
    fetchMe(signal)
      .then((user) => settle(userState(user)))
      .catch(() => settle({ status: "error" }));
    return () => controller.abort();
  }, [attempt]);

  /**
   * Logs in, then asks GET /me to prove that the browser kept the cookie.
   * Not aborted: aborting cannot undo a POST the server may already have done.
   * @param credentials - the email and password
   * @returns resolves when the state is updated
   * @throws ApiError when the login is refused, CookieNotStoredError when the
   * login worked but the next request carries no session
   */
  const logIn = useCallback(async (credentials: Credentials) => {
    await createSession(credentials);
    const next = await confirmedState();
    setState(next);
    if (next.status === "anonymous") throw new CookieNotStoredError();
  }, []);

  /**
   * Logs out. On failure the state stays: the cookie still works, and showing
   * "logged out" on a shared computer would be a lie.
   * @returns resolves when the state is "anonymous"
   * @throws ApiError or TypeError when the server did not confirm
   */
  const logOut = useCallback(async () => {
    await deleteSession();
    setState({ status: "anonymous" });
  }, []);

  /**
   * Goes back to loading and asks GET /me again.
   * @returns nothing
   */
  const retry = useCallback(() => {
    setState({ status: "loading" });
    setAttempt((n) => n + 1);
  }, []);

  // A new object on every render would re-render every useAuth() caller.
  const value = useMemo(() => ({ state, logIn, logOut, retry }), [state, logIn, logOut, retry]);

  return <AuthContext value={value}>{children}</AuthContext>;
}

/**
 * @returns the current auth state and the actions on it
 * @throws Error when called outside AuthProvider
 */
export function useAuth(): Auth {
  const auth = useContext(AuthContext);
  if (!auth) throw new Error("useAuth needs an AuthProvider above it");
  return auth;
}

/**
 * @param user - the answer of fetchMe
 * @returns the "user" state, or "anonymous" when there is none
 */
function userState(user: User | null): AuthState {
  return user ? { status: "user", user } : { status: "anonymous" };
}

/**
 * Asks GET /me right after a login. A failure here is not a failed login (the
 * session exists), so it becomes a state with a retry button, not a form error.
 * @returns the state to show
 */
async function confirmedState(): Promise<AuthState> {
  try {
    return userState(await fetchMe());
  } catch {
    return { status: "error" };
  }
}
