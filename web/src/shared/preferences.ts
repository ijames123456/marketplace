// The language and the color theme. A tiny store outside React: Vue would use a
// module-level ref(); React reads outside state with useSyncExternalStore.
import { useSyncExternalStore } from "react";
import { messages, type Messages } from "./messages";

export type Locale = keyof typeof messages;
export type Theme = "light" | "dark";

interface Preferences {
  locale: Locale;
  theme: Theme;
}

const darkQuery = "(prefers-color-scheme: dark)";
const listeners = new Set<() => void>();
let current: Preferences = { locale: "th", theme: "light" };

/**
 * Reads the saved choices, puts them on <html> and keeps following the system
 * theme and other tabs. Call once before rendering.
 */
export function initPreferences() {
  reload();
  // Adding the same function twice does nothing, so calling this again is safe.
  window.addEventListener("storage", reload); // fires when ANOTHER tab saves
  window.matchMedia?.(darkQuery).addEventListener?.("change", reload);
}

/** Applies the saved choices, or the defaults where nothing is saved. */
function reload() {
  apply({
    locale: read("locale") === "en" ? "en" : "th",
    theme: savedTheme() ?? systemTheme(),
  });
}

/**
 * Changes the language and remembers it.
 * @param locale - the new language
 */
export function setLocale(locale: Locale) {
  write("locale", locale);
  apply({ ...current, locale });
}

/**
 * Changes the theme and remembers it.
 * @param theme - the new theme
 */
export function setTheme(theme: Theme) {
  write("theme", theme);
  apply({ ...current, theme });
}

/**
 * @returns the current language and theme; the component re-renders when they change
 */
export function usePreferences(): Preferences {
  return useSyncExternalStore(subscribe, () => current);
}

/**
 * @returns the messages of the current language
 */
export function useMessages(): Messages {
  return messages[usePreferences().locale];
}

/**
 * Stores the preferences, updates <html> and tells the components.
 * @param next - a new object: React compares references
 */
function apply(next: Preferences) {
  current = next;
  // lang lets screen readers pick the voice; data-theme switches the dark: classes.
  document.documentElement.lang = next.locale;
  document.documentElement.dataset.theme = next.theme;
  listeners.forEach((listener) => listener());
}

/**
 * @param listener - called after every change
 * @returns removes the listener
 */
function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

/**
 * @returns the theme the user chose before, or null when they never chose
 */
function savedTheme(): Theme | null {
  const saved = read("theme");
  return saved === "light" || saved === "dark" ? saved : null;
}

/**
 * @returns the theme of the operating system; "light" where matchMedia is missing (jsdom)
 */
function systemTheme(): Theme {
  return window.matchMedia?.(darkQuery).matches ? "dark" : "light";
}

/**
 * @param key - the storage key
 * @returns the saved value, or null when there is none or storage is blocked
 */
function read(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null; // some privacy settings make every access throw
  }
}

/**
 * Saves a value when the browser allows it.
 * @param key - the storage key
 * @param value - the value to save
 */
function write(key: string, value: string) {
  try {
    localStorage.setItem(key, value);
  } catch {
    // The choice still works until the page is reloaded.
  }
}
