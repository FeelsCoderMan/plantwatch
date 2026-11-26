import "uplot/dist/uPlot.min.css";
import { useMemo } from "react";
import { messageFor } from "@/api/errorMessages";
import { formatClock } from "@/lib/format";
import { ARROW_STEPS } from "@/features/measurements/constants";
import { plotData } from "@/features/measurements/plotData";
import type { TrendPoint } from "@/features/measurements/points";
import { trendSummary } from "@/features/measurements/summary";
import { useUplot } from "@/features/measurements/useUplot";
import type { TrendWindow } from "@/features/measurements/window";
import styles from "@/features/measurements/Trend/Trend.module.css";

type Props = {
  label: string;
  unit: string;
  points: TrendPoint[];
  window: TrendWindow;
  stoppedAt: Date | undefined; // set when updates have stopped
  historyProblem: Error | undefined; // why the back-fill failed, if it did
  onSelect: (from: Date, to: Date) => void; // a drag across the plot
  onBackToLive: () => void; // a double-click on the plot
};

// Trend draws a Quantity over the recent window: one plain line that breaks
// across gaps, with a Caution mark at the right edge when updates stop. Its
// caption says the same in words for screen readers.
export function Trend({
  label,
  unit,
  points,
  window,
  stoppedAt,
  historyProblem,
  onSelect,
  onBackToLive,
}: Props) {
  const data = useMemo(() => plotData(points, window.maxStepMs), [points, window.maxStepMs]);
  const { container, readout, step, clear } = useUplot(data, window, unit, onSelect);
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
        onDoubleClick={onBackToLive}
      />
      <p className={styles.readout} aria-live="polite">
        {readout ? `${readout.value} at ${readout.at}` : ""}
      </p>
      {historyProblem && (
        <p className={styles.historyProblem} role="status">
          Couldn&apos;t load the last {String(window.minutes)} minutes. {messageFor(historyProblem)}
        </p>
      )}
      {stoppedAt && (
        <span
          className={styles.stopMark}
          role="img"
          aria-label={`${label} updates stopped at ${formatClock(stoppedAt)}`}
        />
      )}
      <figcaption className={styles.caption}>
        {trendSummary(label, unit, points, window)}
      </figcaption>
    </figure>
  );
}

// arrowStep maps ← / → to one point back / forward; other keys do nothing.
function arrowStep(key: string): number {
  return ARROW_STEPS[key] ?? 0;
}
