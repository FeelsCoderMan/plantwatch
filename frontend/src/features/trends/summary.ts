import { formatClock, formatValue } from "@/features/measurements/format";
import { gapsIn, type TrendPoint } from "@/features/trends/points";

// trendSummary is the Trend's text alternative: what a sighted operator reads
// off the line, said in words.
export function trendSummary(
  label: string,
  unit: string,
  points: TrendPoint[],
  windowMinutes: number,
  maxStepMs: number,
): string {
  const head = `${label}, last ${String(windowMinutes)} minutes:`;
  const first = points.at(0);
  const last = points.at(-1);
  if (!first || !last) {
    return `${head} no measurements yet.`;
  }
  const values = points.map((p) => p.value);
  const count = points.length === 1 ? "1 measurement" : `${String(points.length)} measurements`;
  const range = `ranging ${formatValue(Math.min(...values))} to ${formatValue(Math.max(...values))} ${unit}`;
  const gaps = gapsIn(points, maxStepMs)
    .map((g) => ` Gap from ${formatClock(g.from)} to ${formatClock(g.to)}.`)
    .join("");
  return `${head} ${count} from ${formatClock(first.at)} to ${formatClock(last.at)}, ${range}.${gaps}`;
}
