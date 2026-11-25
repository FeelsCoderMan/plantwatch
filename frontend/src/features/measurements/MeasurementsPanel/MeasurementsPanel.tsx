import { messageFor } from "@/api/errorMessages";
import type { Measurement } from "@/api/schema";
import {
  formatClock,
  formatValue,
  inDisplayOrder,
  quantityLabel,
} from "@/features/measurements/format";
import { isStale, newestMeasuredAt } from "@/features/measurements/stale";
import { useLatestMeasurements } from "@/features/measurements/useLatestMeasurements";
import { useNow } from "@/features/measurements/useNow";
import { TREND_WINDOW_MS } from "@/features/trends/constants";
import { Trend } from "@/features/trends/Trend/Trend";
import { seriesKey, type TrendPoint } from "@/features/trends/points";
import { useTrendPoints } from "@/features/trends/useTrendPoints";
import { trendWindow, type TrendWindow } from "@/features/trends/window";
import styles from "@/features/measurements/MeasurementsPanel/MeasurementsPanel.module.css";

type Props = {
  refreshIntervalMs: number;
  requestTimeoutMs: number;
  staleAfterMs: number;
};

// MeasurementsPanel shows the newest value of every Quantity the Devices report.
export function MeasurementsPanel({ refreshIntervalMs, requestTimeoutMs, staleAfterMs }: Props) {
  const outcome = useLatestMeasurements(refreshIntervalMs, requestTimeoutMs);
  const now = useNow(refreshIntervalMs);
  const window = trendWindow(now, TREND_WINDOW_MS, staleAfterMs);
  const trends = useTrendPoints(outcome, window, requestTimeoutMs);
  if (!outcome) {
    return <p className={styles.note}>Loading measurements</p>;
  }
  const lastKnown = outcome.measurements ?? [];
  const failed = outcome.problem !== undefined;
  return (
    <section aria-label="Latest measurements" className={styles.panel}>
      {outcome.problem && <ProblemBanner error={outcome.problem} lastKnown={lastKnown} />}
      {isWaitingForFirst(lastKnown, failed) && (
        <p className={styles.note}>Waiting for the first measurement from the sensor.</p>
      )}
      {inDisplayOrder(lastKnown).map((m) => (
        <InstrumentFace
          key={seriesKey(m)}
          measurement={m}
          stale={failed || isStale(m, now, staleAfterMs)}
          trend={trends.series.get(seriesKey(m)) ?? []}
          window={window}
          historyProblem={trends.historyProblem}
        />
      ))}
    </section>
  );
}

// isWaitingForFirst reports whether the backend is fine but has nothing yet.
function isWaitingForFirst(lastKnown: Measurement[], failed: boolean): boolean {
  return !failed && lastKnown.length === 0;
}

// ProblemBanner says what went wrong and, if values are still shown, how old they are.
function ProblemBanner({ error, lastKnown }: { error: Error; lastKnown: Measurement[] }) {
  const newest = newestMeasuredAt(lastKnown);
  return (
    <p role="alert" className={styles.problem}>
      {messageFor(error)}
      {newest && ` Showing values from ${formatClock(newest)}.`}
    </p>
  );
}

type FaceProps = {
  measurement: Measurement;
  stale: boolean;
  trend: TrendPoint[];
  window: TrendWindow;
  historyProblem: Error | undefined;
};

function InstrumentFace({ measurement, stale, trend, window, historyProblem }: FaceProps) {
  return (
    <article data-state={stale ? "stale" : "normal"} className={styles.face}>
      <h2 className={styles.label}>{quantityLabel(measurement.quantity)}</h2>
      <p className={styles.reading}>
        <span className={styles.value}>{formatValue(measurement.value)}</span>
        <span className={styles.unit}>{measurement.unit}</span>
      </p>
      <p className={styles.time}>
        Measured {formatClock(measurement.measuredAt)}
        {stale && <span className={styles.staleTag}>Stale</span>}
      </p>
      <Trend
        label={quantityLabel(measurement.quantity)}
        unit={measurement.unit}
        points={trend}
        window={window}
        stoppedAt={stale ? measurement.measuredAt : undefined}
        historyProblem={historyProblem}
      />
    </article>
  );
}
