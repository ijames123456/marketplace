/**
 * Wraps a promise callback so it does nothing once signal has aborted.
 * A response that arrives after the effect was cleaned up must not
 * overwrite newer state.
 * @param signal - the AbortSignal of the request the callback belongs to
 * @param fn - the callback to run while the request is still current
 * @returns a callback with the same parameter that calls fn only if not aborted
 */
export function unlessAborted<T>(signal: AbortSignal, fn: (value: T) => void): (value: T) => void {
  return (value) => {
    if (!signal.aborted) fn(value);
  };
}
