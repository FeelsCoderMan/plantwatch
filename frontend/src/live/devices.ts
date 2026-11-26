import type { DeviceHealth } from "@/api/schema";

// isOnline reports whether a Device's values can be trusted as current.
export function isOnline(health: DeviceHealth): boolean {
  return health.status === "online";
}

// isDeviceOnline reports whether the named Device is known to be Online. With
// no health for it (not back-filled yet, or not reported) its values can't be
// trusted as current, so they count as Stale too.
export function isDeviceOnline(devices: DeviceHealth[] | undefined, device: string): boolean {
  const health = devices?.find((d) => d.device === device);
  return health !== undefined && isOnline(health);
}

// withBackFill merges back-filled health into what the console holds: the
// back-fill says which Devices exist, and for each the newer observation
// wins, so a status pushed while the back-fill was in flight survives it.
export function withBackFill(
  held: DeviceHealth[] | undefined,
  backFilled: DeviceHealth[],
): DeviceHealth[] {
  return backFilled.map((fresh) => {
    const current = held?.find((d) => d.device === fresh.device);
    return current && isNewer(current, fresh) ? current : fresh;
  });
}

// isNewer reports whether a was observed after b.
function isNewer(a: DeviceHealth, b: DeviceHealth): boolean {
  return observedAt(a) > observedAt(b);
}

// observedAt is when the backend last learned something about the Device:
// its last answer or its last failure, whichever came later.
function observedAt(h: DeviceHealth): number {
  return Math.max(h.lastSeen?.getTime() ?? 0, h.lastErrorAt?.getTime() ?? 0);
}

// withDevice replaces one Device's health in the list, or adds it.
export function withDevice(devices: DeviceHealth[], changed: DeviceHealth): DeviceHealth[] {
  if (!isListed(devices, changed.device)) {
    return [...devices, changed];
  }
  return devices.map((d) => (d.device === changed.device ? changed : d));
}

// isListed reports whether the list already holds device.
function isListed(devices: DeviceHealth[], device: string): boolean {
  return devices.some((d) => d.device === device);
}
