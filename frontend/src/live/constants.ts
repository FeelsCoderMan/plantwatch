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

// The Capabilities the live stream needs (the backend's /api/ws guard): a
// session without every one of them can't watch live updates.
export const LIVE_CAPABILITIES: readonly Capability[] = [
  "read:sensor",
  "read:device_status",
  "read:relay",
  "read:events",
];
