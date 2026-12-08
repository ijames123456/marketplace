import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { StrictMode } from "react";
import { afterEach, expect, test, vi } from "vitest";
import { App } from "./App";

const product = (id: string, name: string) => ({
  id, name, description: "", price_satang: 189000, stock: 1, in_stock: true,
});
const reply = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status });

function stubFetch(handler: (params: URLSearchParams) => Response) {
  const mock = vi.fn(async (url: string) => handler(new URL(url, "http://x").searchParams));
  vi.stubGlobal("fetch", mock);
  return mock;
}

const renderApp = () => render(<StrictMode><App /></StrictMode>);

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
