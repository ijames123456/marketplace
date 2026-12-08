// Turns whatever a login, register or logout call threw into Thai text.
// Pure functions: easy to test without rendering anything.
import { ApiError, type FieldProblem } from "../api/client";
import { errorMessage } from "../shared/errorMessage";

/** The inputs that can show their own error. */
export type FormField = "email" | "password";

/** What a form shows after a failed submit. */
export interface FormProblem {
  message: string | null;
  fields: Partial<Record<FormField, string>>;
}

/** The login succeeded, but the browser did not keep the session cookie. */
export class CookieNotStoredError extends Error {}

// These repeat the server's limits for display only. The server still enforces
// them; if a limit changes there, change the text here.
const fieldText: Record<FormField, string> = {
  email: "กรอกอีเมลให้ถูกรูปแบบ (ไม่เกิน 254 ตัวอักษร)",
  password: "รหัสผ่านต้องยาว 15–128 ตัวอักษร",
};

/**
 * Explains a failed login.
 * @param err - what the login call threw
 * @returns one message that does not say which of email or password was wrong
 */
export function loginProblem(err: unknown): FormProblem {
  if (hasStatus(err, 401)) return formMessage("อีเมลหรือรหัสผ่านไม่ถูกต้อง");
  return formMessage(commonMessage(err));
}

/**
 * Explains a failed registration.
 * @param err - what the register call threw
 * @returns messages next to the fields on 409 and 422, otherwise one for the form
 */
export function registerProblem(err: unknown): FormProblem {
  if (hasStatus(err, 409)) return { message: null, fields: { email: "อีเมลนี้สมัครไว้แล้ว" } };
  if (err instanceof ApiError && err.status === 422) return fieldMessages(err);
  return formMessage(commonMessage(err));
}

/**
 * Explains a failed logout.
 * @param err - what the logout call threw
 * @returns the message to show next to the logout button
 */
export function logoutMessage(err: unknown): string {
  return `ออกจากระบบไม่สำเร็จ: ${commonMessage(err)}`;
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
 * @returns the field messages; entries for unknown fields go to the form message
 */
function fieldMessages(err: ApiError): FormProblem {
  if (err.fields.length === 0) return formMessage(commonMessage(err));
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
 * @returns the message
 */
function commonMessage(err: unknown): string {
  if (err instanceof CookieNotStoredError) {
    return "เข้าสู่ระบบแล้ว แต่เบราว์เซอร์ไม่เก็บ cookie (เช่น ปิด cookie ไว้ หรือเบราว์เซอร์ไม่รับ cookie Secure บน http)";
  }
  if (err instanceof ApiError) return statusMessage(err);
  // fetch rejects with a TypeError when the server cannot be reached at all.
  if (err instanceof TypeError) return "เชื่อมต่อเซิร์ฟเวอร์ไม่ได้";
  return errorMessage(err);
}

/**
 * @param err - a non-2xx answer
 * @returns the message for its status
 */
function statusMessage(err: ApiError): string {
  if (err.status === 403) return "คำขอถูกปฏิเสธเพราะไม่ได้มาจากหน้าเว็บนี้ ลองโหลดหน้าใหม่";
  if (err.status === 413) return "ข้อมูลยาวเกินไป";
  if (err.status >= 500) return "ระบบขัดข้องชั่วคราว ลองใหม่อีกครั้ง";
  return `ส่งไม่สำเร็จ: ${err.message}`; // 400, 415: a bug on our side
}
