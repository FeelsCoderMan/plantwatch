import type { DeviceHealth, Measurement } from "@/api/schema";
import { isDeviceOnline } from "@/features/devices/health";

// isStale reports whether m can't be trusted to describe its Device's
// current state (GLOSSARY: Stale): it is too old, or its Device isn't Online.
export function isStale(
  m: Measurement,
  now: Date,
  staleAfterMs: number,
  devices: DeviceHealth[] | undefined,
): boolean {
  return isTooOld(m, now, staleAfterMs) || !isDeviceOnline(devices, m.device);
}

// isTooOld reports whether m was measured more than staleAfterMs before now.
function isTooOld(m: Measurement, now: Date, staleAfterMs: number): boolean {
  return now.getTime() - m.measuredAt.getTime() > staleAfterMs;
}

// newestMeasuredAt returns the latest measurement time, or undefined for none.
export function newestMeasuredAt(measurements: Measurement[]): Date | undefined {
  return measurements.reduce<Date | undefined>(
    (newest, m) => (newest && newest >= m.measuredAt ? newest : m.measuredAt),
    undefined,
  );
}
