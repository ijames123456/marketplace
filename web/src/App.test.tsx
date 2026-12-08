import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { StrictMode } from "react";
import { MemoryRouter } from "react-router";
import { afterEach, expect, test, vi } from "vitest";
import { App } from "./App";

/**
 * Builds an API product for a test reply.
 * @param id - the product ID
 * @param name - the product name
 * @returns a product in stock with a fixed price
 */
const product = (id: string, name: string) => ({
  id, name, description: "", price_satang: 189000, stock: 1, in_stock: true,
});
/**
 * Builds a fake fetch response.
 * @param body - the value sent as the JSON body
 * @param status - the HTTP status; 200 by default
 * @returns a Response
 */
const reply = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status });

/**
 * Replaces the global fetch with a mock for the current test.
 * @param handler - builds the response from the request's query parameters
 * @returns the mock, so a test can inspect the URLs that were requested
 */
function stubFetch(handler: (params: URLSearchParams) => Response) {
  const mock = vi.fn(async (url: string) => handler(new URL(url, "http://x").searchParams));
  vi.stubGlobal("fetch", mock);
  return mock;
}

/**
 * Renders App inside StrictMode and a MemoryRouter.
 * MemoryRouter keeps the URL in memory, so each test picks its own start page.
 * @param path - the URL to start at; "/" by default
 * @returns the render result of Testing Library
 */
const renderApp = (path = "/") =>
  render(
    <StrictMode>
      <MemoryRouter initialEntries={[path]}>
        <App />
      </MemoryRouter>
    </StrictMode>,
  );

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test("load more appends the next page once and then hides the button", async () => {
  stubFetch((p) =>
    p.get("cursor") === "c1"
      ? reply({ items: [product("p2", "Second")], next_cursor: null })
      : reply({ items: [product("p1", "First")], next_cursor: "c1" }),
  );
  renderApp();

  fireEvent.click(await screen.findByText("โหลดเพิ่ม"));
  await screen.findByText("Second");

  expect(screen.getAllByRole("listitem")).toHaveLength(2);
  expect(screen.queryByText("โหลดเพิ่ม")).toBeNull();
});

test("a new search replaces the results and sends q", async () => {
  const mock = stubFetch((p) =>
    reply({ items: [product("p1", p.get("q") ? "Found" : "Everything")], next_cursor: null }),
  );
  renderApp();
  await screen.findByText("Everything");

  fireEvent.change(screen.getByLabelText("ค้นหาสินค้า"), { target: { value: " หูฟัง & " } });
  fireEvent.click(screen.getByText("ค้นหา"));
  await screen.findByText("Found");

  expect(screen.queryByText("Everything")).toBeNull();
  const lastUrl = new URL(mock.mock.lastCall![0], "http://x");
  expect(lastUrl.searchParams.get("q")).toBe("หูฟัง &");
});

test("shows the Problem Details message and can retry", async () => {
  let fail = true;
  stubFetch(() =>
    fail ? reply({ detail: "try later" }, 503) : reply({ items: [], next_cursor: null }),
  );
  renderApp();
  expect((await screen.findByRole("alert")).textContent).toContain("try later");

  fail = false;
  fireEvent.click(screen.getByText("ลองใหม่"));
  await screen.findByText("ไม่พบสินค้า");
});

test("typing searches without pressing the button, once", async () => {
  const mock = stubFetch((p) =>
    reply({ items: [product("p1", p.get("q") ?? "Everything")], next_cursor: null }),
  );
  renderApp();
  await screen.findByText("Everything");

  const input = screen.getByLabelText("ค้นหาสินค้า");
  for (const value of ["u", "us", "usb"]) fireEvent.change(input, { target: { value } });
  await screen.findByText("usb");

  const sent = mock.mock.calls
    .map((c) => new URL(c[0], "http://x").searchParams.get("q"))
    .filter(Boolean);
  expect(new Set(sent)).toEqual(new Set(["usb"]));
});

test("clicking a product opens its detail page and the link goes back", async () => {
  const item = product("p1", "First");
  const mock = vi.fn(async (url: string) =>
    url.startsWith("/api/products/p1")
      ? reply({ ...item, description: "Full details" })
      : reply({ items: [item], next_cursor: null }),
  );
  vi.stubGlobal("fetch", mock);
  renderApp();

  fireEvent.click(await screen.findByRole("link", { name: "First" }));
  await screen.findByText("Full details");

  fireEvent.click(screen.getByRole("link", { name: /กลับ/ }));
  await screen.findByLabelText("ค้นหาสินค้า");
});

test("an unknown product id says not found", async () => {
  stubFetch(() => reply({ detail: "product not found" }, 404));
  renderApp("/products/nope");
  await screen.findByText("ไม่พบสินค้านี้");
  expect(screen.queryByText("ลองใหม่")).toBeNull(); // retrying a 404 is pointless
});

test("a server error on the detail page can be retried", async () => {
  let fail = true;
  stubFetch(() => (fail ? reply({ detail: "try later" }, 503) : reply(product("p1", "First"))));
  renderApp("/products/p1");
  expect((await screen.findByRole("alert")).textContent).toContain("try later");

  fail = false;
  fireEvent.click(screen.getByText("ลองใหม่"));
  await screen.findByRole("heading", { name: "First" });
});

test("an unknown URL shows a page-not-found message", () => {
  renderApp("/nothing/here");
  screen.getByText("ไม่พบหน้านี้");
});

test("the search comes from the URL", async () => {
  const mock = stubFetch(() => reply({ items: [], next_cursor: null }));
  renderApp("/?q=usb&in_stock=true");
  await screen.findByText("ไม่พบสินค้า");

  expect(screen.getByLabelText<HTMLInputElement>("ค้นหาสินค้า").value).toBe("usb");
  const sent = new URL(mock.mock.lastCall![0], "http://x").searchParams;
  expect([sent.get("q"), sent.get("in_stock")]).toEqual(["usb", "true"]);
});

test("a checkbox ticked while the debounce is waiting stays ticked", async () => {
  const mock = stubFetch(() => reply({ items: [], next_cursor: null }));
  renderApp();
  await screen.findByText("ไม่พบสินค้า");

  fireEvent.change(screen.getByLabelText("ค้นหาสินค้า"), { target: { value: "usb" } });
  fireEvent.click(screen.getByRole("checkbox")); // before the 300 ms pause ends

  await vi.waitFor(() => expect(new URL(mock.mock.lastCall![0], "http://x").searchParams.get("q")).toBe("usb"));
  expect(screen.getByRole<HTMLInputElement>("checkbox").checked).toBe(true);
  expect(new URL(mock.mock.lastCall![0], "http://x").searchParams.get("in_stock")).toBe("true");
});

test("the header link clears the search, in the box too", async () => {
  stubFetch(() => reply({ items: [], next_cursor: null }));
  renderApp("/?q=usb");

  fireEvent.click(screen.getByRole("link", { name: "Marketplace" }));

  await vi.waitFor(() => expect(screen.getByLabelText<HTMLInputElement>("ค้นหาสินค้า").value).toBe(""));
});

test("the page-not-found message links to the product list", async () => {
  stubFetch(() => reply({ items: [], next_cursor: null }));
  renderApp("/nothing/here");

  fireEvent.click(screen.getByRole("link", { name: "ไปหน้ารายการสินค้า" }));

  await screen.findByLabelText("ค้นหาสินค้า");
});

test("the link back from a product keeps the search", async () => {
  const item = product("p1", "First");
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) =>
      url.startsWith("/api/products/p1") ? reply(item) : reply({ items: [item], next_cursor: null }),
    ),
  );
  renderApp("/?q=usb&in_stock=true");

  fireEvent.click(await screen.findByRole("link", { name: "First" }));
  fireEvent.click(await screen.findByRole("link", { name: /กลับ/ }));

  expect(screen.getByLabelText<HTMLInputElement>("ค้นหาสินค้า").value).toBe("usb");
  expect(screen.getByRole<HTMLInputElement>("checkbox").checked).toBe(true);
});
