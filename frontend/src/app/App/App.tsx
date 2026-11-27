import {
  POLL_SUCCESS_REFRESH_MS,
  RECONNECT_INITIAL_MS,
  RECONNECT_MAX_MS,
  REFRESH_INTERVAL_MS,
  REQUEST_TIMEOUT_MS,
  STALE_AFTER_MS,
} from "@/app/constants";
import { Console } from "@/app/Console/Console";
import { SessionGate } from "@/app/SessionGate/SessionGate";
import { liveOptions } from "@/live/liveFeed";
import { ThemeProvider } from "@/components/ThemeProvider/ThemeProvider";
import { ThemeSwitch } from "@/features/theme/ThemeSwitch/ThemeSwitch";

const live = liveOptions(REQUEST_TIMEOUT_MS, {
  initialMs: RECONNECT_INITIAL_MS,
  maxMs: RECONNECT_MAX_MS,
});

// App signs the operator in, then shows the console with production timings;
// the theme switcher sits in the corner of every screen.
export function App() {
  return (
    <ThemeProvider>
      <ThemeSwitch />
      <SessionGate requestTimeoutMs={REQUEST_TIMEOUT_MS} renewBackoff={live.backoff}>
        {(controls) => (
          <Console
            controls={controls}
            live={live}
            refreshIntervalMs={REFRESH_INTERVAL_MS}
            pollSuccessRefreshMs={POLL_SUCCESS_REFRESH_MS}
            staleAfterMs={STALE_AFTER_MS}
          />
        )}
      </SessionGate>
    </ThemeProvider>
  );
}
