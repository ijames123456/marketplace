import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { product, renderApp, reply, stubFetch } from "../test-utils";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

/** Answers GET /me as a logged-in user. */
const alice = () => reply({ id: "u1", email: "alice@example.com" });

const item = { ...product("p1", "Phones"), stock: 5 };

/**
 * @param quantity - units of the one line; 0 gives an empty cart
 * @returns the reply of a cart request
 */
const cartOf = (quantity: number) =>
  reply({
    items: quantity ? [{ product: item, quantity, subtotal_satang: quantity * item.price_satang }] : [],
    total_satang: quantity * item.price_satang,
  });

/**
 * @param name - the accessible name of a button
 * @returns that button
 */
const buttonNamed = (name: string) => screen.getByRole("button", { name }) as HTMLButtonElement;

test("shows lines and the total", async () => {
  stubFetch(() => cartOf(2), alice);
  renderApp("/cart");
  expect(await screen.findByText(/รวม/)).toHaveProperty("textContent", expect.stringContaining("3,780"));
  expect(screen.getByRole("link", { name: "Phones" })).toBeTruthy();
});

test("an empty cart says so", async () => {
  stubFetch(() => cartOf(0), alice);
  renderApp("/cart");
  expect(await screen.findByText("ตะกร้าว่าง")).toBeTruthy();
});

test("a visitor is asked to log in and no cart is requested", async () => {
  const mock = stubFetch(() => cartOf(1));
  renderApp("/cart");
  await screen.findByRole("link", { name: "เข้าสู่ระบบเพื่อดูตะกร้า" });
  expect(mock).not.toHaveBeenCalled();
});

test("a failed load can be retried", async () => {
  let fail = true;
  stubFetch(() => (fail ? reply({ detail: "x" }, 500) : cartOf(0)), alice);
  renderApp("/cart");
  expect((await screen.findByRole("alert")).textContent).toContain("ระบบขัดข้อง");

  fail = false;
  fireEvent.click(screen.getByText("ลองใหม่"));
  await screen.findByText("ตะกร้าว่าง");
});

test("one change at a time: every control waits and a second click sends nothing", async () => {
  let answer: (res: Response) => void = () => {};
  const mock = stubFetch(
    (_, __, init) => (init?.method === "PUT" ? new Promise<Response>((done) => (answer = done)) : cartOf(2)),
    alice,
  );
  renderApp("/cart");
  await screen.findByText(/รวม/);
  mock.mockClear();

  const plus = buttonNamed("เพิ่มจำนวน Phones");
  fireEvent.click(plus);
  fireEvent.click(plus);

  expect(mock).toHaveBeenCalledTimes(1);
  expect(mock.mock.lastCall![1]?.body).toBe('{"quantity":3}');
  expect(buttonNamed("ลดจำนวน Phones").disabled).toBe(true);
  expect(buttonNamed("ลบ Phones").disabled).toBe(true);

  answer(cartOf(3));
  await screen.findByText("3");
  expect(buttonNamed("ลบ Phones").disabled).toBe(false);
});

test("not enough stock keeps the cart and explains", async () => {
  stubFetch((_, __, init) => (init?.method === "PUT" ? reply({ detail: "not enough stock" }, 409) : cartOf(2)), alice);
  renderApp("/cart");
  await screen.findByText(/รวม/);

  fireEvent.click(buttonNamed("เพิ่มจำนวน Phones"));
  expect((await screen.findByRole("alert")).textContent).toBe("สินค้าเหลือไม่พอ");
  expect(screen.getByText("2")).toBeTruthy();
});

test("a full cart is explained", async () => {
  stubFetch((_, path) => (path === "/api/products/p1" ? reply(item) : reply({ detail: "cart is full" }, 409)), alice);
  renderApp("/products/p1");

  fireEvent.click(await screen.findByText("ตั้งจำนวนในตะกร้า"));
  expect((await screen.findByRole("alert")).textContent).toBe("ตะกร้าเต็มแล้ว (สูงสุด 20 รายการ)");
});

test("after a 409 the cart is loaded again", async () => {
  let stock = 5;
  stubFetch((_, __, init) => {
    if (init?.method !== "PUT")
      return reply({ items: [{ product: { ...item, stock }, quantity: 2, subtotal_satang: 2 }], total_satang: 2 });
    stock = 2;
    return reply({ detail: "not enough stock" }, 409);
  }, alice);
  renderApp("/cart");
  await screen.findByText(/รวม/);

  fireEvent.click(buttonNamed("เพิ่มจำนวน Phones"));
  await screen.findByRole("alert");
  await vi.waitFor(() => expect(buttonNamed("เพิ่มจำนวน Phones").disabled).toBe(true));
});

test("remove sends DELETE and shows the empty cart", async () => {
  const mock = stubFetch((_, __, init) => cartOf(init?.method === "DELETE" ? 0 : 1), alice);
  renderApp("/cart");
  await screen.findByText(/รวม/);

  fireEvent.click(buttonNamed("ลบ Phones"));
  await screen.findByText("ตะกร้าว่าง");
  expect(mock.mock.lastCall![0]).toBe("/api/cart/items/p1");
});

test("logging out takes the cart off the screen", async () => {
  stubFetch((_, path) => (path === "/api/cart" ? cartOf(1) : new Response(null, { status: 204 })), alice);
  renderApp("/cart");
  await screen.findByText(/รวม/);

  fireEvent.click(screen.getByText("ออกจากระบบ"));
  await screen.findByRole("link", { name: "เข้าสู่ระบบเพื่อดูตะกร้า" });
  expect(screen.queryByText("Phones")).toBeNull();
});

test("the product page sets the chosen quantity", async () => {
  const mock = stubFetch((_, path) => (path === "/api/products/p1" ? reply(item) : cartOf(3)), alice);
  renderApp("/products/p1");

  fireEvent.change(await screen.findByLabelText("จำนวน"), { target: { value: "3" } });
  fireEvent.click(screen.getByText("ตั้งจำนวนในตะกร้า"));

  expect((await screen.findByText(/ในตะกร้ามี/)).textContent).toContain("3 ชิ้น");
  expect(mock.mock.lastCall![1]?.body).toBe('{"quantity":3}');
});

test("the product page asks a visitor to log in", async () => {
  stubFetch(() => reply(item));
  renderApp("/products/p1");
  expect(await screen.findByRole("link", { name: "เข้าสู่ระบบเพื่อใส่ตะกร้า" })).toBeTruthy();
});
