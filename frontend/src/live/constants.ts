import { MS_PER_MINUTE } from "@/lib/constants";

// How far back the live state keeps Measurements: each Trend's window.
export const TREND_WINDOW_MS = 10 * MS_PER_MINUTE;

// The WebSocket close code the backend sends when the session expires.
export const CLOSE_SESSION_EXPIRED = 4401;

// The Event log, newest first; the console shows the newest EVENTS_SHOWN.
export const EVENTS_SHOWN = 50;
