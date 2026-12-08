import { expect, test } from "vitest";
import { ApiError } from "../../src/api/client";
import { messages } from "../../src/shared/messages";
import { CookieNotStoredError, loginProblem, logoutMessage, registerProblem } from "../../src/auth/authErrors";

/**
 * @param status - the HTTP status
 * @returns an ApiError with that status and no field entries
 */
const failed = (status: number) => new ApiError(status, "detail text", []);

test.each([
  [failed(401), "อีเมลหรือรหัสผ่านไม่ถูกต้อง"],
  [failed(403), "คำขอถูกปฏิเสธ"],
  [failed(413), "ข้อมูลยาวเกินไป"],
  [failed(503), "ระบบขัดข้อง"],
  [failed(415), "ส่งไม่สำเร็จ: detail text"],
  [new TypeError("Failed to fetch"), "เชื่อมต่อเซิร์ฟเวอร์ไม่ได้"],
  [new CookieNotStoredError(), "ไม่เก็บ cookie"],
])("login problem for %s", (err, text) => {
  expect(loginProblem(err, messages.th).message).toContain(text);
});

test("an unknown 422 field is shown on the form", () => {
  const err = new ApiError(422, "invalid", [{ field: "name", message: "name is bad" }]);
  expect(registerProblem(err, messages.th)).toEqual({ message: "name is bad", fields: {} });
});

test("a 422 without field entries still says something", () => {
  expect(registerProblem(failed(422), messages.th).message).toContain("detail text");
});

test("a failed logout says so", () => {
  expect(logoutMessage(failed(503), messages.th)).toMatch(/^ออกจากระบบไม่สำเร็จ: ระบบขัดข้อง/);
});
