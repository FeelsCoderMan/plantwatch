import { deviceErrorMessage } from "@/api/errorMessages";
import type { DeviceHealth } from "@/api/schema";
import { DEVICE_LABELS, STATUS_WORDS } from "@/features/devices/constants";
import { isOnline } from "@/features/devices/health";
import { useLive } from "@/features/live/LiveProvider/LiveProvider";
import { formatClock } from "@/features/measurements/format";
import styles from "@/features/devices/DeviceStrip/DeviceStrip.module.css";

// DeviceStrip says, one line per Device, whether the backend is reaching it:
// its status, when it last answered and, when it isn't Online, why. Grey is
// normal; colour appears only when something is wrong (ISA-101).
export function DeviceStrip() {
  const { devices } = useLive();
  if (!devices) {
    return null;
  }
  return (
    <ul aria-label="Devices" className={styles.strip}>
      {devices.map((d) => (
        <DeviceLine key={d.device} health={d} />
      ))}
    </ul>
  );
}

function DeviceLine({ health }: { health: DeviceHealth }) {
  const error = shownError(health);
  return (
    <li className={styles.device} data-status={health.status}>
      <span className={styles.name}>{deviceLabel(health.device)}</span>
      <span className={styles.status}>{STATUS_WORDS[health.status]}</span>
      {health.lastSeen && (
        <span className={styles.seen}>Last seen {formatClock(health.lastSeen)}</span>
      )}
      {error && <span className={styles.error}>{deviceErrorMessage(error)}</span>}
    </li>
  );
}

// deviceLabel is the Device's on-screen name.
function deviceLabel(device: string): string {
  return DEVICE_LABELS[device] ?? device;
}

// shownError is the last error code worth showing: only while the Device
// isn't Online (it is kept after recovery for the record, not the eye).
function shownError(health: DeviceHealth): string | undefined {
  return isOnline(health) ? undefined : health.lastError;
}
