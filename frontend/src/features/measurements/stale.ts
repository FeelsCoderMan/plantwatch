import type { Measurement } from "../../api/schema";

// isStale reports whether m is too old to describe its Device's current state.
export function isStale(m: Measurement, now: Date, staleAfterMs: number): boolean {
  return now.getTime() - m.measuredAt.getTime() > staleAfterMs;
}

// newestMeasuredAt returns the latest measurement time, or undefined for none.
export function newestMeasuredAt(measurements: Measurement[]): Date | undefined {
  return measurements.reduce<Date | undefined>(
    (newest, m) => (newest && newest >= m.measuredAt ? newest : m.measuredAt),
    undefined,
  );
}
