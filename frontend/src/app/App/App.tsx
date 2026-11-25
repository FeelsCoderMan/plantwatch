import {
  RECONNECT_INITIAL_MS,
  RECONNECT_MAX_MS,
  REFRESH_INTERVAL_MS,
  REQUEST_TIMEOUT_MS,
  STALE_AFTER_MS,
} from "@/constants";
import { DeviceStrip } from "@/features/devices/DeviceStrip/DeviceStrip";
import { LiveProvider } from "@/features/live/LiveProvider/LiveProvider";
import { liveOptions } from "@/features/live/liveFeed";
import { MeasurementsPanel } from "@/features/measurements/MeasurementsPanel/MeasurementsPanel";
import styles from "@/app/App/App.module.css";
import { StatusLine } from "@/app/StatusLine/StatusLine";

const options = liveOptions(REQUEST_TIMEOUT_MS, {
  initialMs: RECONNECT_INITIAL_MS,
  maxMs: RECONNECT_MAX_MS,
});

// App is the console: a header with the live connection's status, then the
// instruments, all fed by one live connection.
export function App() {
  return (
    <LiveProvider options={options}>
      <div className={styles.console}>
        <header className={styles.header}>
          <h1 className={styles.title}>Plant console</h1>
          <StatusLine />
        </header>
        <main>
          <DeviceStrip />
          <MeasurementsPanel
            refreshIntervalMs={REFRESH_INTERVAL_MS}
            staleAfterMs={STALE_AFTER_MS}
          />
        </main>
      </div>
    </LiveProvider>
  );
}
