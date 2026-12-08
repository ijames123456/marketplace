import { expect, test } from "vitest";
import { safeFrom } from "../../src/auth/safeFrom";

test.each(["/products/p1", "/?q=usb&in_stock=true", "/registered-items", "/products/p1#top"])(
  "safeFrom keeps %s",
  (from) => {
    expect(safeFrom(from)).toBe(from);
  },
);

// Each of these either leaves the site, loops back to a form, or is not a path.
// A browser drops tabs and newlines from a URL and reads "\" as "/".
test.each([
  "//evil.com",
  "/\\evil.com",
  "/\t/evil.com",
  "/\n/evil.com",
  "/..//evil.com",
  "https://evil.com",
  "/login",
  "/register?x=1",
  "/Login/",
  "/login//",
  "/register///?x=1",
  "//[",
  "//evil.com:99999",
  "",
  5,
  undefined,
])("safeFrom rejects %j", (from) => {
  expect(safeFrom(from)).toBe("/");
});
