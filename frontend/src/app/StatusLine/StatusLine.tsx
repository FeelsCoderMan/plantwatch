import { formatClock } from "@/features/measurements/format";
import { useLive } from "@/features/live/LiveProvider/LiveProvider";
import styles from "@/app/StatusLine/StatusLine.module.css";
import { STATUS_TEXT } from "@/app/constants";

// StatusLine says whether live updates are arriving, and when the backend
// last sent anything. It reads the panel's live connection; it opens none.
export function StatusLine() {
  const { connection, updatedAt } = useLive();
  return (
    <p className={styles.status} role="status" data-state={connection}>
      <span>{STATUS_TEXT[connection]}</span>
      {updatedAt && <span className={styles.updated}>Updated {formatClock(updatedAt)}</span>}
    </p>
  );
}
