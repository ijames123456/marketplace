// Where to go after login. A value that decides a redirect is untrusted input:
// without this check it could send the user to another site (an open redirect).

// Pages that only make sense before logging in.
const forms = new Set(["/login", "/register"]);

/**
 * Picks where to go after login.
 * @param from - the path the login link came from; any value
 * @returns the normalized path when it stays on this site and is not a form page, otherwise "/"
 */
export function safeFrom(from: unknown): string {
  if (typeof from !== "string" || !from.startsWith("/")) return "/";
  // Let the same parser the browser uses decide what the string means. Checking
  // the text by hand misses that it drops tabs and newlines and reads "\" as "/".
  const url = parsePath(from);
  if (url?.origin !== window.location.origin) return "/"; // null (unparsable) lands here too
  // "/..//evil.com" stays here but normalizes to "//evil.com", which would leave.
  if (url.pathname.startsWith("//") || isForm(url.pathname)) return "/";
  return url.pathname + url.search + url.hash;
}

/**
 * Parses from the way the browser would.
 * @param from - a string starting with "/"
 * @returns the URL, or null when it does not parse ("//[" is a broken host)
 */
function parsePath(from: string): URL | null {
  try {
    return new URL(from, window.location.origin);
  } catch {
    return null; // throwing here would blank the login page during render
  }
}

/**
 * Reports whether a path is a login or register form page.
 * @param pathname - a parsed path
 * @returns true when the router would show a form page for it ("/Login/" too)
 */
function isForm(pathname: string): boolean {
  // The lookbehind lets a match start only at the first slash of a run. Without it
  // the engine retries from every slash, which is quadratic on a long run.
  return forms.has(pathname.toLowerCase().replace(/(?<!\/)\/+$/, ""));
}
