import { useEffect, useState } from "react";

/**
 * Returns the current time in milliseconds, updated on an interval.
 * Pass `enabled: false` to stop ticking when nothing on screen needs a live clock.
 */
export function useNow(intervalMs = 1_000, enabled = true) {
  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    if (!enabled) return;

    const interval = window.setInterval(() => setNow(Date.now()), intervalMs);
    return () => window.clearInterval(interval);
  }, [enabled, intervalMs]);

  return now;
}
