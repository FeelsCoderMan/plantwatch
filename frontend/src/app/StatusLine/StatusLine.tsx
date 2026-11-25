import { REFRESH_INTERVAL_MS, REQUEST_TIMEOUT_MS } from "@/constants";
import { formatClock } from "@/features/measurements/format";
import {
  type LatestOutcome,
  useLatestMeasurements,
} from "@/features/measurements/useLatestMeasurements";
import styles from "@/app/StatusLine/StatusLine.module.css";
import { STATUS_TEXT } from "@/app/constants";

// StatusLine says whether the console is in touch with the backend, and when
// it last heard from it. It shares the panel's query, so it adds no requests.
export function StatusLine() {
  const outcome = useLatestMeasurements(REFRESH_INTERVAL_MS, REQUEST_TIMEOUT_MS);
  const state = connectionState(outcome);
  return (
    <p className={styles.status} role="status" data-state={state}>
      <span>{STATUS_TEXT[state]}</span>
      {outcome?.answeredAt && (
        <span className={styles.updated}>Updated {formatClock(outcome.answeredAt)}</span>
      )}
    </p>
  );
}

// connectionState names where the console stands with the backend.
function connectionState(outcome: LatestOutcome | undefined): keyof typeof STATUS_TEXT {
  if (outcome?.problem) {
    return "fault";
  }
  return outcome?.answeredAt ? "connected" : "connecting";
}
