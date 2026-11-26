import {
  DEVICE_STATES,
  DEVICES_TEXT,
  POLL_SUCCESS_TEXT,
  SERVICE_UNAVAILABLE_STATUS,
} from "@/features/devices/constants";
import { StateBadge } from "@/components/StateBadge/StateBadge";
import { StateLegend } from "@/components/StateLegend/StateLegend";
import { BackendErrorAnswer } from "@/api/errors";
import { deviceErrorMessage, messageFor } from "@/api/errorMessages";
import type { DeviceHealth } from "@/api/schema";
import { usePollSuccess, type PollSuccessState } from "@/features/devices/usePollSuccess";
import { isOnline } from "@/live/devices";
import { useLive } from "@/live/LiveProvider/LiveProvider";
import { deviceLabel, formatClock } from "@/lib/format";
import styles from "@/features/devices/DeviceStrip/DeviceStrip.module.css";

type Props = {
  requestTimeoutMs: number;
  pollSuccessRefreshMs: number; // how often poll success is asked for again
};

// DeviceStrip says, one line per Device, whether the backend is reaching it:
// its status, when it last answered and, when it isn't Online, why; and how
// many of its Polls were answered lately, as Prometheus says. Each status
// has its colour and word; the heading's "ⓘ" explains them all.
export function DeviceStrip({ requestTimeoutMs, pollSuccessRefreshMs }: Props) {
  const { devices } = useLive();
  const pollSuccess = usePollSuccess(requestTimeoutMs, pollSuccessRefreshMs);
  if (!devices) {
    return null;
  }
  return (
    <section aria-label={DEVICES_TEXT.heading} className={styles.section}>
      <div className={styles.head}>
        <h2 className={styles.heading}>{DEVICES_TEXT.heading}</h2>
        <StateLegend
          name={DEVICES_TEXT.legendName}
          title={DEVICES_TEXT.legendTitle}
          entries={Object.values(DEVICE_STATES)}
        />
      </div>
      <ul aria-label={DEVICES_TEXT.heading} className={styles.strip}>
        {devices.map((d) => (
          <DeviceLine key={d.device} health={d} pollSuccess={pollSuccess} />
        ))}
      </ul>
    </section>
  );
}

function DeviceLine({
  health,
  pollSuccess,
}: {
  health: DeviceHealth;
  pollSuccess: PollSuccessState;
}) {
  const error = shownError(health);
  const line = pollSuccessLine(pollSuccess, health.device);
  return (
    <li className={styles.device} data-status={health.status}>
      <span className={styles.name}>{deviceLabel(health.device)}</span>
      <StateBadge state={DEVICE_STATES[health.status]} />
      {health.lastSeen && (
        <span className={styles.seen}>Last seen {formatClock(health.lastSeen)}</span>
      )}
      {error && <span className={styles.error}>{deviceErrorMessage(error)}</span>}
      {line && <span className={styles.pollSuccess}>{line}</span>}
    </li>
  );
}

// pollSuccessLine says how many of device's Polls were answered lately;
// nothing before the first answer. The last answer stays while later asks
// fail; with none, the failure is said ("Can't reach Prometheus." when it is
// Prometheus that is down).
function pollSuccessLine(state: PollSuccessState, device: string): string | undefined {
  if (state.ratios) {
    const ratio = state.ratios.find((r) => r.device === device)?.ratio;
    return ratio === null || ratio === undefined
      ? POLL_SUCCESS_TEXT.notYet
      : `${percent(ratio)} % ${POLL_SUCCESS_TEXT.answered}`;
  }
  if (state.problem) {
    return isPrometheusDown(state.problem)
      ? POLL_SUCCESS_TEXT.unreachable
      : messageFor(state.problem);
  }
  return undefined;
}

// isPrometheusDown reports whether the backend said Prometheus couldn't answer (503).
function isPrometheusDown(error: Error): boolean {
  return error instanceof BackendErrorAnswer && error.status === SERVICE_UNAVAILABLE_STATUS;
}

// percent writes a share as a percentage to one decimal, without a
// trailing ".0" (100 %, 99.7 %).
function percent(ratio: number): string {
  return String(Number((ratio * 100).toFixed(1)));
}

// shownError is the last error code worth showing: only while the Device
// isn't Online (it is kept after recovery for the record, not the eye).
function shownError(health: DeviceHealth): string | undefined {
  return isOnline(health) ? undefined : health.lastError;
}
