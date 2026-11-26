import type uPlot from "uplot";
import { gapsIn, type TrendPoint } from "@/features/measurements/points";
import { toSeconds } from "@/lib/time";

// plotData turns points into uPlot's columns (seconds, values). Inside every
// gap it adds one null at the gap's middle, so the line breaks there instead
// of joining across. The middle keeps the break far from real points, so the
// crosshair never confuses the two.
export function plotData(points: TrendPoint[], maxStepMs: number): uPlot.AlignedData {
  const breakAfter = new Map(gapsIn(points, maxStepMs).map((g) => [g.from.getTime(), g]));
  const xs: number[] = [];
  const ys: (number | null)[] = [];
  for (const p of points) {
    xs.push(toSeconds(p.at));
    ys.push(p.value);
    const gap = breakAfter.get(p.at.getTime());
    if (gap) {
      xs.push((toSeconds(gap.from) + toSeconds(gap.to)) / 2);
      ys.push(null);
    }
  }
  return [xs, ys];
}
