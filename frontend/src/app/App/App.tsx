import { REFRESH_INTERVAL_MS, REQUEST_TIMEOUT_MS, STALE_AFTER_MS } from "@/constants";
import { MeasurementsPanel } from "@/features/measurements/MeasurementsPanel/MeasurementsPanel";
import styles from "@/app/App/App.module.css";
import { StatusLine } from "@/app/StatusLine/StatusLine";

// App is the console: a header with the connection status, then the instruments.
export function App() {
  return (
    <div className={styles.console}>
      <header className={styles.header}>
        <h1 className={styles.title}>Plant console</h1>
        <StatusLine />
      </header>
      <main>
        <MeasurementsPanel
          refreshIntervalMs={REFRESH_INTERVAL_MS}
          requestTimeoutMs={REQUEST_TIMEOUT_MS}
          staleAfterMs={STALE_AFTER_MS}
        />
      </main>
    </div>
  );
}
