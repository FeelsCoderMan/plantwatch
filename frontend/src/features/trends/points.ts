import type { Measurement } from "@/api/schema";

// TrendPoint is one Measurement's place on a Trend.
export type TrendPoint = { at: Date; value: number };

// seriesKey names one Trend: a Device's Quantity.
export function seriesKey(m: { device: string; quantity: string }): string {
  return `${m.device}/${m.quantity}`;
}

// pointsBySeries groups Measurements into one oldest-first series per Device
// and Quantity, keeping each Measurement once and only those from windowStart on.
export function pointsBySeries(
  measurements: Measurement[],
  windowStart: Date,
): Map<string, TrendPoint[]> {
  const series = new Map<string, TrendPoint[]>();
  for (const m of uniqueSince(measurements, windowStart)) {
    const key = seriesKey(m);
    series.set(key, [...(series.get(key) ?? []), { at: m.measuredAt, value: m.value }]);
  }
  return series;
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

// Gap is a stretch with no Measurements longer than the stale threshold.
export type Gap = { from: Date; to: Date };

// gapsIn finds every gap between consecutive points longer than maxStepMs.
export function gapsIn(points: TrendPoint[], maxStepMs: number): Gap[] {
  return consecutivePairs(points)
    .filter(([previous, next]) => isGap(previous, next, maxStepMs))
    .map(([previous, next]) => ({ from: previous.at, to: next.at }));
}

// consecutivePairs returns each point with the one after it.
function consecutivePairs<T>(items: T[]): [T, T][] {
  return items.slice(1).map((next, i) => [items[i] as T, next]);
}

// isGap reports whether two consecutive points are too far apart to join.
function isGap(previous: TrendPoint, next: TrendPoint, maxStepMs: number): boolean {
  return next.at.getTime() - previous.at.getTime() > maxStepMs;
}
