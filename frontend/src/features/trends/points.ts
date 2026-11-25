import type { Measurement } from "@/api/schema";

// TrendPoint is one Measurement's place on a Trend.
export type TrendPoint = { at: Date; value: number };

// pointsByQuantity merges history and newly polled Measurements into one
// oldest-first series per Quantity, keeping each Measurement once and only
// those inside [windowStart, now].
export function pointsByQuantity(
  measurements: Measurement[],
  windowStart: Date,
): Map<string, TrendPoint[]> {
  const unique = new Map<string, Measurement>();
  for (const m of measurements) {
    if (m.measuredAt >= windowStart) {
      unique.set(`${m.quantity}@${String(m.measuredAt.getTime())}`, m);
    }
  }
  const series = new Map<string, TrendPoint[]>();
  for (const m of [...unique.values()].sort(
    (a, b) => a.measuredAt.getTime() - b.measuredAt.getTime(),
  )) {
    series.set(m.quantity, [
      ...(series.get(m.quantity) ?? []),
      { at: m.measuredAt, value: m.value },
    ]);
  }
  return series;
}

// Gap is a stretch with no Measurements longer than the stale threshold.
export type Gap = { from: Date; to: Date };

// gapsIn finds every gap between consecutive points longer than maxStepMs.
export function gapsIn(points: TrendPoint[], maxStepMs: number): Gap[] {
  const gaps: Gap[] = [];
  points.forEach((point, i) => {
    const previous = i > 0 ? points[i - 1] : undefined;
    if (previous && isGap(previous, point, maxStepMs)) {
      gaps.push({ from: previous.at, to: point.at });
    }
  });
  return gaps;
}

// isGap reports whether two consecutive points are too far apart to join.
function isGap(previous: TrendPoint, next: TrendPoint, maxStepMs: number): boolean {
  return next.at.getTime() - previous.at.getTime() > maxStepMs;
}
