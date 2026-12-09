import { useEffect, useState } from "react";

/**
 * @param end - a Date.now() value
 * @returns whole seconds until then, rounded up so "0" means it is over; never negative
 */
function secondsUntil(end: number): number {
  return Math.max(0, Math.ceil((end - Date.now()) / 1000));
}

/**
 * Counts down once a second until zero.
 * @param seconds - where to start
 * @param onTick - receives the seconds left after each tick
 * @returns a function that stops the timer
 */
function startCountdown(seconds: number, onTick: (left: number) => void): () => void {
  // A deadline, not "subtract one": a background tab slows timers down, and this stays right.
  const end = Date.now() + seconds * 1000;
  const id = setInterval(() => {
    const left = secondsUntil(end);
    onTick(left);
    if (left === 0) clearInterval(id);
  }, 1000);
  return () => clearInterval(id);
}

/**
 * Seconds left of a wait the server asked for (Retry-After). The deadline starts when the
 * effect runs, a few milliseconds after the reply, and the full wait is shown until the first tick.
 * @param seconds - the wait, or null when there is none
 * @param restartKey - a new value starts the wait again, even for the same number of seconds
 * @returns the seconds left; 0 when there is no wait or it is over
 */
export function useCountdown(seconds: number | null, restartKey: unknown): number {
  const [left, setLeft] = useState<{ key: unknown; value: number } | null>(null);

  useEffect(() => {
    if (seconds === null) return undefined;
    return startCountdown(seconds, (value) => setLeft({ key: restartKey, value }));
  }, [seconds, restartKey]);

  if (seconds === null) return 0;
  // Until the first tick, or after the key changed, the whole wait is still ahead.
  return left !== null && left.key === restartKey ? left.value : seconds;
}
