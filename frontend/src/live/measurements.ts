import type { Measurement } from "@/api/schema";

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

// seriesKey names one series: a Device's Quantity (one Trend, one latest value).
export function seriesKey(m: { device: string; quantity: string }): string {
  return `${m.device}/${m.quantity}`;
}

// uniqueSince keeps each Measurement once (by series and time), drops those
// before windowStart, and orders the rest oldest first.
export function uniqueSince(measurements: Measurement[], windowStart: Date): Measurement[] {
  const unique = new Map<string, Measurement>();
  for (const m of measurements) {
    if (m.measuredAt >= windowStart) {
      unique.set(`${seriesKey(m)}@${String(m.measuredAt.getTime())}`, m);
    }
  }
  return [...unique.values()].sort((a, b) => a.measuredAt.getTime() - b.measuredAt.getTime());
}
