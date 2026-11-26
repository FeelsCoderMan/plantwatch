import { useEffect, useState } from "react";

// useNow returns the current time, refreshed every intervalMs, so age-based
// labels (Stale) update even when the data itself hasn't changed.
export function useNow(intervalMs: number): Date {
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const timer = setInterval(() => {
      setNow(new Date());
    }, intervalMs);
    return () => {
      clearInterval(timer);
    };
  }, [intervalMs]);
  return now;
}
