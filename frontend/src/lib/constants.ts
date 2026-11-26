// How each known Device is named on screen; others show their own name.
export const DEVICE_LABELS: Readonly<Record<string, string>> = {
  sensor: "Sensor",
  relay_card: "Relay card",
};

// How a Device status is named inside a sentence (e.g. an Event's).
export const STATUS_NAMES = {
  unknown: "Unknown",
  online: "Online",
  degraded: "Degraded",
  offline: "Offline",
} as const;

// How Fan control's Modes are named on screen.
export const FAN_MODE_NAMES = { auto: "Auto", manual: "Manual" } as const;
