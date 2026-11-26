// What the strip says for each Device status.
export const STATUS_WORDS = {
  unknown: "Waiting for the first poll",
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

// The status for "a dependency the backend needs can't answer" (e.g. Prometheus).
export const SERVICE_UNAVAILABLE_STATUS = 503;
