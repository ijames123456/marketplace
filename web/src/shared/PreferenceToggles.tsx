import { setLocale, setTheme, useMessages, usePreferences } from "./preferences";
import { outlineButton } from "./ui";

/**
 * The language and dark mode buttons of the header.
 * @returns the two buttons
 */
export function PreferenceToggles() {
  const { locale, theme } = usePreferences();
  const t = useMessages();
  const other = locale === "th" ? "en" : "th";
  const dark = theme === "dark";

  return (
    <div className="flex gap-2">
      {/* The label is written in the language it switches to, so its reader can find it. */}
      <button type="button" lang={other} onClick={() => setLocale(other)} className={outlineButton}>
        {other === "en" ? "English" : "ไทย"}
      </button>
      {/* A toggle keeps one name and reports on or off with aria-pressed. */}
      <button
        type="button"
        aria-label={t.darkMode}
        aria-pressed={dark}
        onClick={() => setTheme(dark ? "light" : "dark")}
        className={`${outlineButton} min-w-10`}
      >
        <span aria-hidden="true">{dark ? "☀" : "☾"}</span>
      </button>
    </div>
  );
}
