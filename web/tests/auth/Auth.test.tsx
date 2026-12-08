import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { noContent, product, renderApp, reply, stubFetch } from "../test-utils";

const user = { id: "u_1", email: "a@example.com" };

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

/**
 * A fake API that remembers whether someone is logged in, like the real cookie.
 * @param override - answers a request itself, or returns null for the default
 * @returns the fetch mock and the mutable server state
 */
function fakeApi(override: (path: string) => Response | Promise<Response> | null = () => null) {
  const server = { loggedIn: false };
  const mock = stubFetch(
    (_, path, init) => override(path) ?? answer(server, path, init?.method),
    () => (server.loggedIn ? reply(user) : reply({ detail: "log in first" }, 401)),
  );
  return { mock, server };
}

/**
 * The successful answers of the fake API.
 * @param server - the login state, changed by login and logout
 * @param path - the request path
 * @param method - the request method; undefined means GET
 * @returns the response
 */
function answer(server: { loggedIn: boolean }, path: string, method?: string): Response {
  if (path === "/api/users") return reply(user, 201);
  if (path === "/api/sessions") {
    server.loggedIn = true;
    return reply(user, 201);
  }
  if (method === "DELETE") {
    server.loggedIn = false;
    return noContent();
  }
  return reply({ items: [], next_cursor: null });
}

/**
 * Types into the email and password boxes and presses the form's button.
 * @param button - the button text
 * @param password - what to type as the password
 */
async function submitForm(button: string, password = "a long enough password ") {
  fireEvent.change(await screen.findByLabelText("อีเมล"), { target: { value: user.email } });
  fireEvent.change(screen.getByLabelText("รหัสผ่าน"), { target: { value: password } });
  fireEvent.click(screen.getByRole("button", { name: button }));
}

/**
 * @param mock - the fetch mock
 * @param path - the request path
 * @returns the recorded requests to that path
 */
const callsTo = (mock: ReturnType<typeof stubFetch>, path: string) => mock.mock.calls.filter(([url]) => url === path);

test("a visitor sees the login and register links", async () => {
  fakeApi();
  renderApp();
  await screen.findByRole("link", { name: "เข้าสู่ระบบ" });
  expect(screen.getByRole("link", { name: "สมัครสมาชิก" })).toBeTruthy();
});

test("a logged-in user sees the email and the logout button", async () => {
  fakeApi().server.loggedIn = true;
  renderApp();
  await screen.findByText(user.email);
  expect(screen.getByRole("button", { name: "ออกจากระบบ" })).toBeTruthy();
});

test("login sends JSON with the password untouched and goes to the list", async () => {
  const { mock } = fakeApi();
  renderApp("/login");
  await submitForm("เข้าสู่ระบบ");
  await screen.findByText(user.email);
  await screen.findByLabelText("ค้นหาสินค้า");

  const [, init] = callsTo(mock, "/api/sessions")[0]!;
  expect(init?.method).toBe("POST");
  expect(init?.headers).toEqual({ "Content-Type": "application/json" });
  expect(JSON.parse(String(init?.body))).toEqual({ email: user.email, password: "a long enough password " });
});

test.each([
  [401, "อีเมลหรือรหัสผ่านไม่ถูกต้อง"],
  [403, "คำขอถูกปฏิเสธ"],
  [413, "ข้อมูลยาวเกินไป"],
  [503, "ระบบขัดข้อง"],
])("login %i shows its message, keeps the email and can be sent again", async (status, text) => {
  let fail = true;
  fakeApi((path) => (fail && path === "/api/sessions" ? reply({ detail: "no" }, status) : null));
  renderApp("/login");
  await submitForm("เข้าสู่ระบบ");

  expect((await screen.findByRole("alert")).textContent).toContain(text);
  expect(screen.getByLabelText<HTMLInputElement>("อีเมล").value).toBe(user.email);

  fail = false;
  fireEvent.click(screen.getByRole("button", { name: "เข้าสู่ระบบ" }));
  await screen.findByText(user.email);
});

test("login says when the server cannot be reached", async () => {
  fakeApi((path) => (path === "/api/sessions" ? Promise.reject(new TypeError("Failed to fetch")) : null));
  renderApp("/login");
  await submitForm("เข้าสู่ระบบ");
  expect((await screen.findByRole("alert")).textContent).toContain("เชื่อมต่อเซิร์ฟเวอร์ไม่ได้");
});

test("login warns when the browser did not keep the cookie", async () => {
  fakeApi((path) => (path === "/api/sessions" ? reply(user, 201) : null)); // never logs in
  renderApp("/login");
  await submitForm("เข้าสู่ระบบ");

  expect((await screen.findByRole("alert")).textContent).toContain("ไม่เก็บ cookie");
  expect(screen.queryByText(user.email)).toBeNull();
});

test("a failed GET /me after login offers a retry, not a failed login", async () => {
  const server = { loggedIn: false };
  let down = false;
  stubFetch(
    (_, path, init) => {
      down = path === "/api/sessions"; // GET /me breaks right after the login
      return answer(server, path, init?.method);
    },
    () => {
      if (down) return reply({ detail: "try later" }, 503);
      return server.loggedIn ? reply(user) : reply({}, 401);
    },
  );
  renderApp("/login");
  await submitForm("เข้าสู่ระบบ");

  const retry = await screen.findByRole("button", { name: "ลองใหม่" });
  expect((await screen.findByRole<HTMLButtonElement>("button", { name: "เข้าสู่ระบบ" })).disabled).toBe(false);

  // Only the header alerts: the form must not report a failed login.
  expect(screen.getAllByRole("alert")).toHaveLength(1);
  expect(screen.getByRole("status").textContent).toContain("ก่อนเข้าสู่ระบบ");

  down = false;
  fireEvent.click(retry);
  await screen.findByText(user.email);
  await screen.findByLabelText("ค้นหาสินค้า");
});

test("a waiting login disables the button", async () => {
  const waiting = new Promise<Response>(() => {}); // never answers
  fakeApi((path) => (path === "/api/sessions" ? waiting : null));
  renderApp("/login");
  await submitForm("เข้าสู่ระบบ");

  const button = screen.getByRole<HTMLButtonElement>("button", { name: "กำลังส่ง…" });
  expect(button.disabled).toBe(true);
});

test("register shows each 422 message next to its field", async () => {
  const errors = [
    { field: "email", message: "bad" },
    { field: "password", message: "short" },
  ];
  fakeApi((path) => (path === "/api/users" ? reply({ detail: "invalid", errors }, 422) : null));
  renderApp("/register");
  await submitForm("สมัครสมาชิก", "short");

  await screen.findByText("กรอกอีเมลให้ถูกรูปแบบ (ไม่เกิน 254 ตัวอักษร)");
  screen.getByText("รหัสผ่านต้องยาว 15–128 ตัวอักษร");
  expect(screen.getByLabelText("อีเมล").getAttribute("aria-invalid")).toBe("true");
  expect(screen.getByLabelText("รหัสผ่าน").getAttribute("aria-invalid")).toBe("true");
});

test("register 409 says the email is taken", async () => {
  fakeApi((path) => (path === "/api/users" ? reply({ detail: "taken" }, 409) : null));
  renderApp("/register");
  await submitForm("สมัครสมาชิก");
  await screen.findByText("อีเมลนี้สมัครไว้แล้ว");
  expect(screen.getByLabelText("อีเมล").getAttribute("aria-invalid")).toBe("true");
});

test("register goes to the login page with the email filled in", async () => {
  fakeApi();
  renderApp("/register");
  await submitForm("สมัครสมาชิก");

  expect((await screen.findByRole("status")).textContent).toContain("สมัครสำเร็จ");
  expect(screen.getByLabelText<HTMLInputElement>("อีเมล").value).toBe(user.email);
  expect(screen.getByLabelText<HTMLInputElement>("รหัสผ่าน").value).toBe("");
});

test("register, login and logout write nothing to Web Storage", async () => {
  const write = vi.spyOn(Storage.prototype, "setItem");
  fakeApi();
  renderApp("/register");
  await submitForm("สมัครสมาชิก");
  await screen.findByText(/สมัครสำเร็จ/);
  await submitForm("เข้าสู่ระบบ");
  fireEvent.click(await screen.findByRole("button", { name: "ออกจากระบบ" }));
  await screen.findByRole("link", { name: "เข้าสู่ระบบ" });

  expect(write).not.toHaveBeenCalled();
  expect(localStorage.length + sessionStorage.length).toBe(0);
});

test("a failed logout keeps the user and says why", async () => {
  const api = fakeApi((path) => (path === "/api/sessions/current" ? reply({ detail: "no" }, 503) : null));
  api.server.loggedIn = true;
  renderApp();
  fireEvent.click(await screen.findByRole("button", { name: "ออกจากระบบ" }));

  expect((await screen.findByRole("alert")).textContent).toContain("ออกจากระบบไม่สำเร็จ");
  screen.getByText(user.email);
});

test("a failed GET /me can be retried", async () => {
  let fail = true;
  stubFetch(
    () => reply({ items: [], next_cursor: null }),
    () => (fail ? reply({ detail: "try later" }, 503) : reply(user)),
  );
  renderApp();
  const retry = await screen.findByRole("button", { name: "ลองใหม่" });

  fail = false;
  fireEvent.click(retry);
  expect(await screen.findByText(user.email)).toBeTruthy();
});

test("login returns to the page the login link was on", async () => {
  fakeApi((path) => (path === "/api/products/p1" ? reply(product("p1", "First")) : null));
  renderApp("/products/p1");
  fireEvent.click(await screen.findByRole("link", { name: "เข้าสู่ระบบ" }));
  await submitForm("เข้าสู่ระบบ");

  await screen.findByRole("heading", { name: "First" });
  expect(await screen.findByText(user.email)).toBeTruthy();
});

test.each(["/login", "/register"])("%s redirects a logged-in user to the list", async (path) => {
  fakeApi().server.loggedIn = true;
  renderApp(path);
  await screen.findByLabelText("ค้นหาสินค้า");
  expect(screen.queryByLabelText("รหัสผ่าน")).toBeNull();
});
