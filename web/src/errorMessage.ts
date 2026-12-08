/**
 * Turns anything thrown into text for the screen.
 * @param err - the rejection value; not always an Error in JavaScript
 * @returns err.message for an Error, otherwise String(err)
 */
export function errorMessage(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}
