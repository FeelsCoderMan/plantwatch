import { describeEvent } from "@/features/events/describe";
import { useLive } from "@/features/live/LiveProvider/LiveProvider";
import { formatClock } from "@/features/measurements/format";
import styles from "@/features/events/EventLog/EventLog.module.css";

// EventLog lists the newest Events, newest first, each as a sentence;
// problems in fault red.
export function EventLog() {
  const { events } = useLive();
  return (
    <section aria-label="Events" className={styles.panel}>
      <h2 className={styles.heading}>Events</h2>
      <ol className={styles.list}>
        {events.map((e) => {
          const { sentence, problem } = describeEvent(e);
          return (
            <li key={e.id} className={styles.event} data-problem={problem}>
              <time className={styles.time} dateTime={e.at.toISOString()}>
                {formatClock(e.at)}
              </time>
              <span>{sentence}</span>
            </li>
          );
        })}
      </ol>
    </section>
  );
}
