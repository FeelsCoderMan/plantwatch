import type { Measurement } from "@/api/schema";
import { seriesKey, uniqueSince } from "@/live/measurements";

// TrendPoint is one Measurement's place on a Trend.
export type TrendPoint = { at: Date; value: number };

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
