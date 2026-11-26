import type { DeviceHealth } from "@/api/schema";
import type { LegendEntry } from "@/components/StateLegend/StateLegend";

// Every Device status: its word, colour and meaning (shown in the Devices
// section's explanation, in this order).
export const DEVICE_STATES = {
  online: { label: "Online", tone: "ok", meaning: "The last poll was answered." },
  degraded: {
    label: "Degraded",
    tone: "caution",
    meaning: "The last poll failed. The server is trying again.",
  },
  offline: {
    label: "Offline",
    tone: "fault",
    meaning:
      "Three polls in a row failed. The server keeps trying, and the device comes back by itself.",
  },
  unknown: {
    label: "Waiting for the first poll",
    tone: "neutral",
    outline: true,
    meaning: "The console hasn't heard from this device yet.",
  },
} as const satisfies Record<DeviceHealth["status"], LegendEntry>;

// The Devices section's heading and its explanation button.
export const DEVICES_TEXT = {
  heading: "Devices",
  legendName: "What the device states mean",
  legendTitle: "Device states",
} as const;

// What a Device's poll success line says (from Prometheus).
export const POLL_SUCCESS_TEXT = {
  answered: "of Polls answered in the last 5 minutes (Prometheus)",
  notYet: "Poll success from Prometheus isn't available yet.",
  unreachable: "Can't reach Prometheus.",
} as const;

// The status for "a dependency the backend needs can't answer" (e.g. Prometheus).
export const SERVICE_UNAVAILABLE_STATUS = 503;
