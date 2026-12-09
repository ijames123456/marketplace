import { useState } from "react";
import { Link, useLocation } from "react-router";
import type { User } from "../api/auth";
import { useAuth } from "./AuthProvider";
import { useMessages } from "../shared/preferences";
import { logoutMessage } from "./authErrors";
import type { LoginState } from "../shared/routerState";
import { link, outlineButton } from "../shared/ui";

/**
 * The right side of the header.
 * @returns nothing while loading, otherwise links, the user, or a retry button
 */
export function UserMenu() {
  const t = useMessages();
  const { state, retry } = useAuth();
  const { pathname, search } = useLocation(); // Vue: useRoute().fullPath

  switch (state.status) {
    case "loading":
      return null;
    case "anonymous":
      return (
        <nav aria-label={t.account} className="flex gap-4">
          {/* state travels in the history entry, not in the URL. */}
          <Link to="/login" state={{ from: pathname + search } satisfies LoginState} className={link}>
            {t.logIn}
          </Link>
          <Link to="/register" className={link}>
            {t.register}
          </Link>
        </nav>
      );
    case "user":
      return <SignedIn user={state.user} />;
    case "error":
      return (
        <div className="flex items-center gap-3">
          <p role="alert" className="text-red-700 dark:text-red-300">
            {t.authCheckFailed}
          </p>
          <button type="button" onClick={retry} className={outlineButton}>
            {t.retry}
          </button>
        </div>
      );
  }
}

/**
 * The logged-in user and the logout button.
 * @param props.user - who is logged in
 * @returns the email, the button and any logout error
 */
function SignedIn({ user }: Readonly<{ user: User }>) {
  const t = useMessages();
  const { logOut } = useAuth();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<unknown>(null);

  /**
   * Logs out and reports a failure next to the button.
   * @returns resolves when the attempt is over; it never rejects
   */
  async function handleLogOut() {
    setPending(true);
    setError(null);
    try {
      await logOut();
    } catch (err) {
      setError(err);
    } finally {
      setPending(false);
    }
  }

  return (
    <div className="flex flex-wrap items-center justify-end gap-3">
      <Link to="/chat" className={link}>
        {t.assistant}
      </Link>
      <Link to="/cart" className={link}>
        {t.cart}
      </Link>
      <span className="break-all text-stone-600 dark:text-stone-400">{user.email}</span>
      <button type="button" onClick={handleLogOut} disabled={pending} className={outlineButton}>
        {pending ? t.loggingOut : t.logOut}
      </button>
      {error !== null && (
        <p role="alert" className="text-red-700 dark:text-red-300">
          {logoutMessage(error, t)}
        </p>
      )}
    </div>
  );
}
