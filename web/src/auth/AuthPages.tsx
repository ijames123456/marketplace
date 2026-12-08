// The /login and /register pages. Both are one form with different words.
import { useId, useState, type ReactNode, type SubmitEvent } from "react";
import { Link, Navigate, useLocation, useNavigate } from "react-router";
import { registerUser, type Credentials } from "../api/auth";
import { useAuth } from "./AuthProvider";
import { loginProblem, registerProblem, type FormProblem } from "./authErrors";
import type { LoginState } from "../shared/routerState";
import { safeFrom } from "./safeFrom";
import { alertBox, button, input, link, Loading, surface } from "../shared/ui";

/**
 * The /login page. After a successful login the state becomes "user" and this
 * component redirects by rendering, so no navigate() call is needed.
 * @returns a spinner, a redirect, or the form
 */
export function LoginPage() {
  const { state, logIn } = useAuth();
  // RegisterPage and the header link pass these in the history state.
  const passed: LoginState = useLocation().state ?? {};

  if (state.status === "loading") return <Loading />;
  // Convenience only, like a Vue navigation guard. The API does the real check.
  if (state.status === "user") return <Navigate to={safeFrom(passed.from)} replace />;

  // "error" can follow a login that worked: warn, or the user sends the form
  // again and opens a second session. It can also be a failed first check, so
  // the text must make sense before anything was sent.
  const unconfirmed = state.status === "error";

  return (
    <CredentialsForm
      title="เข้าสู่ระบบ"
      submitLabel="เข้าสู่ระบบ"
      passwordAutoComplete="current-password"
      initialEmail={passed.email}
      notice={loginNotice(unconfirmed, passed.registered)}
      onSubmit={logIn}
      toProblem={loginProblem}
      footer={
        <Link to="/register" className={link}>
          สมัครบัญชีใหม่
        </Link>
      }
    />
  );
}

/**
 * Picks the message above the login form.
 * @param unconfirmed - whether the login state could not be checked
 * @param registered - whether the user comes from a successful registration
 * @returns an amber warning, a green welcome, or nothing
 */
function loginNotice(unconfirmed: boolean, registered?: boolean): ReactNode {
  // <output> has the "status" role built in; it is inline, hence "block".
  if (unconfirmed) {
    return (
      <output className="block rounded-xl bg-amber-50 p-4 text-amber-800">
        ยังตรวจสอบการเข้าสู่ระบบไม่ได้ กด “ลองใหม่” ด้านบนก่อนเข้าสู่ระบบ
      </output>
    );
  }
  if (!registered) return null;
  return <output className="block rounded-xl bg-emerald-50 p-4 text-emerald-700">สมัครสำเร็จ เข้าสู่ระบบได้เลย</output>;
}

/**
 * The /register page. Registering does not log in, so success goes to /login.
 * @returns a spinner, a redirect when already logged in, otherwise the form
 */
export function RegisterPage() {
  const { state } = useAuth();
  const navigate = useNavigate(); // Vue: useRouter().push

  /**
   * Creates the account and moves to the login page with the email filled in.
   * @param credentials - the email and password
   * @returns resolves after the navigation has started
   * @throws ApiError when the server refuses
   */
  async function register(credentials: Credentials) {
    const user = await registerUser(credentials);
    // void: navigate may return a promise, and nothing here waits for it.
    void navigate("/login", { state: { email: user.email, registered: true } satisfies LoginState });
  }

  if (state.status === "loading") return <Loading />;
  if (state.status === "user") return <Navigate to="/" replace />;

  return (
    <CredentialsForm
      title="สมัครสมาชิก"
      submitLabel="สมัครสมาชิก"
      passwordAutoComplete="new-password"
      passwordHint="อย่างน้อย 15 ตัวอักษร"
      onSubmit={register}
      toProblem={registerProblem}
      footer={
        <Link to="/login" className={link}>
          มีบัญชีแล้ว ไปหน้าเข้าสู่ระบบ
        </Link>
      }
    />
  );
}

// One value for the submit, so "pending and failed" cannot happen.
type Submit = { status: "idle" } | { status: "pending" } | { status: "failed"; problem: FormProblem };

interface CredentialsFormProps {
  title: string;
  submitLabel: string;
  passwordAutoComplete: "current-password" | "new-password";
  passwordHint?: string;
  initialEmail?: string;
  notice?: ReactNode;
  onSubmit: (credentials: Credentials) => Promise<void>;
  toProblem: (err: unknown) => FormProblem;
  footer: ReactNode;
}

/**
 * The email and password form.
 * Readonly props: a component must not change its props, as in Vue.
 * @param props - the texts (notice is hidden once a submit fails), the autocomplete hint, what to do on submit, how to
 * explain its failure, and the link under the button
 * @returns the form
 */
function CredentialsForm(props: Readonly<CredentialsFormProps>) {
  const [email, setEmail] = useState(props.initialEmail ?? "");
  const [password, setPassword] = useState("");
  const [submit, setSubmit] = useState<Submit>({ status: "idle" });
  const pending = submit.status === "pending";
  const problem = submit.status === "failed" ? submit.problem : null;

  /**
   * Sends the form once and keeps what was typed if it fails.
   * @param event - the submit event; its page reload is cancelled
   * @returns resolves when the attempt is over; it never rejects
   */
  async function handleSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault(); // Vue: @submit.prevent
    setSubmit({ status: "pending" });
    try {
      // Sent exactly as typed: spaces in a password are part of it.
      await props.onSubmit({ email, password });
      setSubmit({ status: "idle" });
    } catch (err) {
      setSubmit({ status: "failed", problem: props.toProblem(err) });
    }
  }

  // noValidate: the server owns the rules, so its answer is what the user sees.
  // No maxLength on the password: the browser would cut a pasted one silently.
  return (
    <form noValidate onSubmit={handleSubmit} className={`${surface} mx-auto flex max-w-md flex-col gap-4 p-6`}>
      <h2 className="text-2xl/relaxed font-bold">{props.title}</h2>
      {!problem && props.notice}
      {problem?.message && (
        <p role="alert" className={alertBox}>
          {problem.message}
        </p>
      )}
      <TextField
        label="อีเมล"
        type="email"
        autoComplete="username"
        value={email}
        onChange={setEmail}
        error={problem?.fields.email}
      />
      <TextField
        label="รหัสผ่าน"
        type="password"
        autoComplete={props.passwordAutoComplete}
        value={password}
        onChange={setPassword}
        error={problem?.fields.password}
        hint={props.passwordHint}
      />
      <button type="submit" disabled={pending} className={button}>
        {pending ? "กำลังส่ง…" : props.submitLabel}
      </button>
      <p className="text-center">{props.footer}</p>
    </form>
  );
}

interface TextFieldProps {
  label: string;
  type: "email" | "password";
  autoComplete: string;
  value: string;
  onChange: (value: string) => void;
  error?: string;
  hint?: string;
}

/**
 * A labelled input with its hint and error.
 * @param props - the label, input attributes, value, change handler and texts
 * @returns the field
 */
function TextField({ label, type, autoComplete, value, onChange, error, hint }: Readonly<TextFieldProps>) {
  const id = useId(); // Vue 3.5: useId()
  const hintId = hint ? `${id}-hint` : undefined;
  const errorId = error ? `${id}-error` : undefined;
  // Screen readers read these after the label.
  const describedBy = [hintId, errorId].filter(Boolean).join(" ") || undefined;

  return (
    <div className="flex flex-col gap-1">
      <label htmlFor={id} className="font-medium">
        {label}
      </label>
      <input
        id={id}
        className={input}
        type={type}
        autoComplete={autoComplete}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy}
      />
      {hint && (
        <p id={hintId} className="text-sm text-stone-600">
          {hint}
        </p>
      )}
      {error && (
        <p id={errorId} role="alert" className="text-red-700">
          {error}
        </p>
      )}
    </div>
  );
}
