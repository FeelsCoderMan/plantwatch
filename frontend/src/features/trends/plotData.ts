import type uPlot from "uplot";
import { BREAK_OFFSET_S } from "@/features/trends/constants";
import { gapsIn, type TrendPoint } from "@/features/trends/points";

// plotData turns points into uPlot's columns (seconds, values), inserting a
// null inside every gap so the line breaks there instead of joining across.
export function plotData(points: TrendPoint[], maxStepMs: number): uPlot.AlignedData {
  const gapStarts = new Set(gapsIn(points, maxStepMs).map((g) => g.from.getTime()));
  const xs: number[] = [];
  const ys: (number | null)[] = [];
  for (const p of points) {
    xs.push(seconds(p.at));
    ys.push(p.value);
    if (gapStarts.has(p.at.getTime())) {
      xs.push(seconds(p.at) + BREAK_OFFSET_S);
      ys.push(null);
    }
  }
  return [xs, ys];
}

function seconds(at: Date): number {
  return at.getTime() / 1_000;
}
