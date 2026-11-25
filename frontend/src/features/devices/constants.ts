// How each known Device is named on screen; others show their own name.
export const DEVICE_LABELS: Readonly<Record<string, string>> = {
  sensor: "Sensor",
};

// What the strip says for each Device status.
export const STATUS_WORDS = {
  unknown: "Waiting for the first poll",
  online: "Online",
  degraded: "Degraded",
  offline: "Offline",
} as const;
