import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { initPreferences } from "../src/shared/preferences";
import { renderApp, reply, stubFetch } from "./test-utils";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  localStorage.clear();
  initPreferences(); // the store lives outside React, so reset it for the next test
});

test("the language button translates the page and is remembered", async () => {
  stubFetch(() => reply({ items: [], next_cursor: null }));
  renderApp();
  fireEvent.click(await screen.findByRole("button", { name: "English" }));

  expect(screen.getByLabelText("Search products")).toBeTruthy();
  expect(document.documentElement.lang).toBe("en");
  expect(localStorage.getItem("locale")).toBe("en");
});

test("an error already on the screen changes language too", async () => {
  stubFetch(() => reply({}, 401));
  renderApp("/login");
  fireEvent.click(await screen.findByRole("button", { name: "เข้าสู่ระบบ" }));
  await screen.findByText("อีเมลหรือรหัสผ่านไม่ถูกต้อง");

  fireEvent.click(screen.getByRole("button", { name: "English" }));
  expect(screen.getByRole("alert").textContent).toBe("Wrong email or password");
});

test("the dark mode button switches the theme and is remembered", () => {
  stubFetch(() => reply({ items: [], next_cursor: null }));
  renderApp();
  const toggle = screen.getByRole("button", { name: "โหมดมืด" });
  fireEvent.click(toggle);

  expect(document.documentElement.dataset.theme).toBe("dark");
  expect(toggle.getAttribute("aria-pressed")).toBe("true");
  expect(localStorage.getItem("theme")).toBe("dark");
});

test.each([
  [null, true, "dark"],
  ["light", true, "light"],
  ["dark", false, "dark"],
])("saved theme %s with a dark system %s gives %s", (saved, systemDark, theme) => {
  if (saved) localStorage.setItem("theme", saved);
  vi.stubGlobal("matchMedia", () => ({ matches: systemDark }));
  initPreferences();
  expect(document.documentElement.dataset.theme).toBe(theme);
});

test("a failed load is explained in the chosen language", async () => {
  stubFetch(() => Promise.reject(new TypeError("Failed to fetch")));
  renderApp();
  expect((await screen.findByRole("alert")).textContent).toContain("เชื่อมต่อเซิร์ฟเวอร์ไม่ได้");

  fireEvent.click(screen.getByRole("button", { name: "English" }));
  expect(screen.getByRole("alert").textContent).toContain("Cannot reach the server");
});

test("a choice saved by another tab is applied", () => {
  initPreferences();
  localStorage.setItem("theme", "dark");
  window.dispatchEvent(new StorageEvent("storage", { key: "theme" }));
  expect(document.documentElement.dataset.theme).toBe("dark");
});
