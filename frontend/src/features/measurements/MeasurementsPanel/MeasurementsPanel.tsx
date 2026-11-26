import { messageFor } from "@/api/errorMessages";
import type { Measurement } from "@/api/schema";
import { inDisplayOrder, quantityLabel } from "@/features/measurements/quantities";
import { formatClock, formatValue } from "@/lib/format";
import { isStale, newestMeasuredAt } from "@/live/stale";
import { useNow } from "@/hooks/useNow";
import { useLive } from "@/live/LiveProvider/LiveProvider";
import { TREND_WINDOW_MS } from "@/live/constants";
import { Trend } from "@/features/measurements/Trend/Trend";
import { pointsBySeries, type TrendPoint } from "@/features/measurements/points";
import { seriesKey } from "@/live/measurements";
import { trendWindow, type TrendWindow } from "@/features/measurements/window";
import styles from "@/features/measurements/MeasurementsPanel/MeasurementsPanel.module.css";

type Props = {
  refreshIntervalMs: number; // how often age-based labels (Stale) are re-checked
  staleAfterMs: number;
};

// MeasurementsPanel shows the newest value of every Quantity the Devices
// report, each with its Trend, as pushed live by the backend.
export function MeasurementsPanel({ refreshIntervalMs, staleAfterMs }: Props) {
  const live = useLive();
  const now = useNow(refreshIntervalMs);
  const window = trendWindow(now, TREND_WINDOW_MS, staleAfterMs);
  if (isLoading(live.latest, live.problem)) {
    return <p className={styles.note}>Loading measurements</p>;
  }
  const trends = pointsBySeries(live.recent, window.start);
  const lastKnown = live.latest ?? [];
  const failed = live.problem !== undefined;
  return (
    <section aria-label="Latest measurements" className={styles.panel}>
      {live.problem && <ProblemBanner error={live.problem} lastKnown={lastKnown} />}
      {isWaitingForFirst(lastKnown, failed) && (
        <p className={styles.note}>Waiting for the first measurement from the sensor.</p>
      )}
      {inDisplayOrder(lastKnown).map((m) => (
        <InstrumentFace
          key={seriesKey(m)}
          measurement={m}
          stale={isStale(m, now, staleAfterMs, live.devices)}
          trend={trends.get(seriesKey(m)) ?? []}
          window={window}
          historyProblem={live.historyProblem}
        />
      ))}
    </section>
  );
}

// isLoading reports whether nothing is known yet, not even a failure.
function isLoading(latest: Measurement[] | undefined, problem: Error | undefined): boolean {
  return latest === undefined && problem === undefined;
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
