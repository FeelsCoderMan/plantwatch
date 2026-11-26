// How each known Device is named on screen; others show their own name.
export const DEVICE_LABELS: Readonly<Record<string, string>> = {
  sensor: "Sensor",
  relay_card: "Relay card",
};

// What the strip says for each Device status.
export const STATUS_WORDS = {
  unknown: "Waiting for the first poll",
  online: "Online",
  degraded: "Degraded",
  offline: "Offline",
} as const;

// How a Device status is named inside a sentence (e.g. an Event's).
export const STATUS_NAMES = {
  unknown: "Unknown",
  online: "Online",
  degraded: "Degraded",
  offline: "Offline",
} as const;

// What a Device's poll success line says (from Prometheus).
export const POLL_SUCCESS_TEXT = {
  answered: "of Polls answered in the last 5 minutes (Prometheus)",
  notYet: "Poll success from Prometheus isn't available yet.",
  unreachable: "Can't reach Prometheus.",
} as const;
