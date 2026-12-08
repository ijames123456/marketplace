import { useState } from "react";
import { Link, useLocation } from "react-router";
import type { User } from "../api/auth";
import { useAuth } from "./AuthProvider";
import { logoutMessage } from "./authErrors";
import type { LoginState } from "../shared/routerState";
import { link, outlineButton } from "../shared/ui";

/**
 * The right side of the header.
 * @returns nothing while loading, otherwise links, the user, or a retry button
 */
export function UserMenu() {
  const { state, retry } = useAuth();
  const { pathname, search } = useLocation(); // Vue: useRoute().fullPath

  switch (state.status) {
    case "loading":
      return null;
    case "anonymous":
      return (
        <nav aria-label="บัญชี" className="flex gap-4">
          {/* state travels in the history entry, not in the URL. */}
          <Link to="/login" state={{ from: pathname + search } satisfies LoginState} className={link}>
            เข้าสู่ระบบ
          </Link>
          <Link to="/register" className={link}>
            สมัครสมาชิก
          </Link>
        </nav>
      );
    case "user":
      return <SignedIn user={state.user} />;
    case "error":
      return (
        <div className="flex items-center gap-3">
          <p role="alert" className="text-red-700">
            ตรวจสอบการเข้าสู่ระบบไม่สำเร็จ
          </p>
          <button type="button" onClick={retry} className={outlineButton}>
            ลองใหม่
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
function SignedIn({ user }: { user: User }) {
  const { logOut } = useAuth();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string | null>(null);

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
      setError(logoutMessage(err));
    } finally {
      setPending(false);
    }
  }

  return (
    <div className="flex flex-wrap items-center justify-end gap-3">
      <Link to="/cart" className={link}>
        ตะกร้า
      </Link>
      <span className="break-all text-stone-600">{user.email}</span>
      <button type="button" onClick={handleLogOut} disabled={pending} className={outlineButton}>
        {pending ? "กำลังออก…" : "ออกจากระบบ"}
      </button>
      {error && (
        <p role="alert" className="text-red-700">
          {error}
        </p>
      )}
    </div>
  );
}
