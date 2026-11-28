import type { Capability } from "@/api/schema";
import { MS_PER_MINUTE } from "@/lib/constants";

// How far back the live state keeps Measurements: each Trend's window.
export const TREND_WINDOW_MS = 10 * MS_PER_MINUTE;

// The WebSocket close code the backend sends when the session expires.
export const CLOSE_SESSION_EXPIRED = 4401;

// The Event log, newest first; the console shows the newest EVENTS_SHOWN.
export const EVENTS_SHOWN = 50;

// The Trend's back-fill (up to ~1,200 Measurements, ~130 KB) gets this many
// times a quick request's time limit: it is the one large answer, and a slow
// first load shouldn't cost the Trend its history.
export const HISTORY_TIMEOUT_FACTOR = 5;

// What each back-fill request needs the session to hold (the backend's guard
// on its route): one the session may not read is never sent.
export const BACK_FILL_NEEDS = {
  devices: "read:device_status",
  latest: "read:sensor",
  history: "read:sensor",
  relays: "read:relay",
  fanControls: "read:relay",
} as const satisfies Record<string, Capability>;

// The Capabilities the live stream carries (the backend's /api/ws guard): a
// session holding any one of them watches live updates, of what it may read.
export const LIVE_CAPABILITIES: readonly Capability[] = [
  "read:sensor",
  "read:device_status",
  "read:relay",
  "read:events",
];
