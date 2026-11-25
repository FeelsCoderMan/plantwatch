import { formatClock, formatValue } from "@/features/measurements/format";
import { gapsIn, type TrendPoint } from "@/features/trends/points";
import type { TrendWindow } from "@/features/trends/window";

// trendSummary is the Trend's text alternative: what a sighted operator reads
// off the line, said in words.
export function trendSummary(
  label: string,
  unit: string,
  points: TrendPoint[],
  window: TrendWindow,
): string {
  const head = `${label}, last ${String(window.minutes)} minutes:`;
  const first = points.at(0);
  const last = points.at(-1);
  if (!first || !last) {
    return `${head} no measurements yet.`;
  }
  const values = points.map((p) => p.value);
  const range = `ranging ${formatValue(Math.min(...values))} to ${formatValue(Math.max(...values))} ${unit}`;
  const gaps = gapsIn(points, window.maxStepMs)
    .map((g) => ` Gap from ${formatClock(g.from)} to ${formatClock(g.to)}.`)
    .join("");
  return `${head} ${measurementCount(points)} from ${formatClock(first.at)} to ${formatClock(last.at)}, ${range}.${gaps}`;
}

// measurementCount says how many points there are, in words.
function measurementCount(points: TrendPoint[]): string {
  const n = points.length;
  return n === 1 ? "1 measurement" : `${String(n)} measurements`;
}
