import { BackendErrorAnswer, UnreadableAnswerError } from "../../api/errors";
import type { Measurement } from "../../api/schema";
import { formatClock, formatValue, inDisplayOrder, quantityLabel } from "./format";
import { isStale, newestMeasuredAt } from "./stale";
import { useLatestMeasurements } from "./useLatestMeasurements";
import { useNow } from "./useNow";
import styles from "./MeasurementsPanel.module.css";

type Props = {
  refreshIntervalMs: number;
  requestTimeoutMs: number;
  staleAfterMs: number;
};

// MeasurementsPanel shows the newest value of every Quantity the Devices report.
export function MeasurementsPanel({ refreshIntervalMs, requestTimeoutMs, staleAfterMs }: Props) {
  const outcome = useLatestMeasurements(refreshIntervalMs, requestTimeoutMs);
  const now = useNow(refreshIntervalMs);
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
          key={`${m.device}/${m.quantity}`}
          measurement={m}
          stale={failed || isStale(m, now, staleAfterMs)}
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
      {problemMessage(error)}
      {newest && ` Showing values from ${formatClock(newest)}.`}
    </p>
  );
}

function problemMessage(error: Error): string {
  if (error instanceof BackendErrorAnswer) {
    return `The backend answered with an error (${String(error.status)}).`;
  }
  if (error instanceof UnreadableAnswerError) {
    return "The backend sent measurements in a format this console can't read.";
  }
  return "Can't reach the backend.";
}

function InstrumentFace({ measurement, stale }: { measurement: Measurement; stale: boolean }) {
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
    </article>
  );
}
