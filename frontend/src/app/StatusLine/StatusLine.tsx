import { StateBadge } from "@/components/StateBadge/StateBadge";
import { StateLegend } from "@/components/StateLegend/StateLegend";
import { formatClock } from "@/lib/format";
import { useLive } from "@/live/LiveProvider/LiveProvider";
import styles from "@/app/StatusLine/StatusLine.module.css";
import { CONNECTION_STATES, STATUS_LEGEND_TEXT } from "@/app/constants";

// StatusLine says whether live updates are arriving, and when Measurements
// last arrived; its "ⓘ" explains the states. It reads the panel's live
// connection; it opens none.
export function StatusLine() {
  const { connection, updatedAt } = useLive();
  return (
    <div className={styles.line}>
      <p className={styles.status} role="status" data-state={connection}>
        <StateBadge state={CONNECTION_STATES[connection]} />
        {updatedAt && <span className={styles.updated}>Updated {formatClock(updatedAt)}</span>}
      </p>
      <StateLegend
        name={STATUS_LEGEND_TEXT.name}
        title={STATUS_LEGEND_TEXT.title}
        entries={Object.values(CONNECTION_STATES)}
      />
    </div>
  );
}
