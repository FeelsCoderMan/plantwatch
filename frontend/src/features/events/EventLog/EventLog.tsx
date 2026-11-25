import { useEffect } from "react";
import { messageFor } from "@/api/errorMessages";
import { describeEvent } from "@/features/events/describe";
import { useLive, useLiveFeed } from "@/features/live/LiveProvider/LiveProvider";
import { formatClock } from "@/features/measurements/format";
import styles from "@/features/events/EventLog/EventLog.module.css";

// EventLog lists the newest Events, newest first, each as a sentence;
// problems in fault red. Showing it asks the live feed for them (once; the
// feed keeps them current, including after a reconnect).
export function EventLog() {
  const feed = useLiveFeed();
  const { events, eventsProblem } = useLive();

  useEffect(() => {
    feed.watchEvents();
  }, [feed]);

  return (
    <section aria-label="Events" className={styles.panel}>
      <h2 className={styles.heading}>Events</h2>
      {eventsProblem && (
        <p role="alert" className={styles.problem}>
          {messageFor(eventsProblem)}
        </p>
      )}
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
