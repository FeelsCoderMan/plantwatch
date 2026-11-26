// The Event types this console puts into words (the backend's names).
export const EVENT_TYPES = {
  relaySwitched: "relay_switched",
  relaySwitchFailed: "relay_switch_failed",
  deviceStatusChanged: "device_status_changed",
  fanAutoSwitched: "fan_auto_switched",
  fanControlChanged: "fan_control_changed",
} as const;

// The Actor the backend names for things the platform did itself.
export const SYSTEM_ACTOR = "system";

// What the Events section says beyond each Event's own sentence.
export const EVENT_TEXT = {
  system: "System",
  unrecognised: "Something happened (unrecognised event).",
} as const;

// How a Device status is named inside a sentence (e.g. an Event's).
export const STATUS_NAMES = {
  unknown: "Unknown",
  online: "Online",
  degraded: "Degraded",
  offline: "Offline",
} as const;
