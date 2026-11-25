import "uplot/dist/uPlot.min.css";
import { useMemo } from "react";
import { formatClock } from "@/features/measurements/format";
import { ARROW_STEPS } from "@/features/trends/constants";
import { plotData } from "@/features/trends/plotData";
import type { TrendPoint } from "@/features/trends/points";
import { trendSummary } from "@/features/trends/summary";
import { useUplot } from "@/features/trends/useUplot";
import styles from "@/features/trends/Trend/Trend.module.css";

type Props = {
  label: string;
  unit: string;
  points: TrendPoint[];
  windowStart: Date;
  now: Date;
  maxStepMs: number; // a longer step between points is a gap
  stoppedAt: Date | undefined; // set when updates have stopped
};

// Trend draws a Quantity over the recent window: one plain line that breaks
// across gaps, with a Caution mark at the right edge when updates stop. Its
// caption says the same in words for screen readers.
export function Trend({ label, unit, points, windowStart, now, maxStepMs, stoppedAt }: Props) {
  const data = useMemo(() => plotData(points, maxStepMs), [points, maxStepMs]);
  const { container, readout, step, clear } = useUplot(
    data,
    windowStart.getTime() / 1_000,
    now.getTime() / 1_000,
    unit,
  );
  const windowMinutes = Math.round((now.getTime() - windowStart.getTime()) / 60_000);
  return (
    <figure className={styles.trend}>
      <div
        ref={container}
        className={styles.plot}
        tabIndex={0}
        aria-label={`${label} trend. Use the left and right arrow keys to read values.`}
        onKeyDown={(e) => {
          const by = arrowStep(e.key);
          if (by !== 0) {
            e.preventDefault();
            step(by);
          }
        }}
        onBlur={clear}
      />
      <p className={styles.readout} aria-live="polite">
        {readout ? `${readout.value} at ${readout.at}` : ""}
      </p>
      {stoppedAt && (
        <span
          className={styles.stopMark}
          role="img"
          aria-label={`${label} updates stopped at ${formatClock(stoppedAt)}`}
        />
      )}
      <figcaption className={styles.caption}>
        {trendSummary(label, unit, points, windowMinutes, maxStepMs)}
      </figcaption>
    </figure>
  );
}

// arrowStep maps ← / → to one point back / forward; other keys do nothing.
function arrowStep(key: string): number {
  return ARROW_STEPS[key] ?? 0;
}
