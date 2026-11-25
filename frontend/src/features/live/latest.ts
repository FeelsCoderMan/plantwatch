import type { Measurement } from "@/api/schema";
import { seriesKey } from "@/features/trends/points";

// newestPerSeries keeps the newest Measurement of each Device and Quantity,
// whatever order they arrive in. Of two with the same time, the later one
// in the list wins.
export function newestPerSeries(measurements: Measurement[]): Measurement[] {
  const newest = new Map<string, Measurement>();
  for (const m of measurements) {
    const key = seriesKey(m);
    const held = newest.get(key);
    if (!held || isAtLeastAsNew(m, held)) {
      newest.set(key, m);
    }
  }
  return [...newest.values()];
}

function isAtLeastAsNew(m: Measurement, than: Measurement): boolean {
  return m.measuredAt >= than.measuredAt;
}
