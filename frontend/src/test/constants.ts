// The wall clock during each panel test (only Date is faked; timers run normally).
export const NOW = new Date("2026-11-25T10:42:07Z");

// A measurement time 1 s before NOW: fresh.
export const FRESH = "2026-11-25T10:42:06Z";

// A measurement time 17 s before NOW: past the 3 s stale threshold.
export const OLD = "2026-11-25T10:41:50Z";

// Fast polling keeps tests quick.
export const REFRESH_MS = 50;

// Same stale rule as production: 3 s.
export const STALE_AFTER_MS = 3_000;

// Short, so a never-answering backend resolves quickly.
export const REQUEST_TIMEOUT_MS = 100;

// Several more refresh cycles: how long a screen must hold steady.
export const SETTLE_MS = 5 * REFRESH_MS + REQUEST_TIMEOUT_MS;

// How often the steady-screen check looks.
export const SAMPLE_EVERY_MS = 10;

// The close code the backend sends when it drops a console ("going away").
export const CLOSE_GOING_AWAY = 1001;

// Short reconnect backoff, so reconnecting tests stay quick.
export const RECONNECT_INITIAL_MS = 20;
export const RECONNECT_MAX_MS = 80;

// A slow back-fill answer that still beats REQUEST_TIMEOUT_MS, so a push can
// arrive before it.
export const BACK_FILL_DELAY_MS = REQUEST_TIMEOUT_MS / 2;

// The close code the backend sends when a session expires.
export const CLOSE_SESSION_EXPIRED = 4401;

// The test relay card's Channel labels, Channel 1 first.
export const RELAY_LABELS = [
  "Fan 1",
  "Heater",
  "Lighting",
  "Aux Power",
  "Pump",
  "Alarm",
  "Spare 7",
  "Spare 8",
];

// When test sessions expire (later than any test runs).
export const SESSION_EXPIRES = "2026-11-25T18:42:07Z";

// Capabilities of the two demo Roles.
export const VIEWER_PERMS = ["read:sensor", "read:relay", "read:events", "read:device_status"];
export const OPERATOR_PERMS = [...VIEWER_PERMS, "write:relay", "write:thresholds"];

// How often the Device strip asks for poll success in tests (15 s live).
export const POLL_SUCCESS_REFRESH_MS = 150;

// The Grafana address the tests are built with (vite.config.ts test.env).
export const TEST_GRAFANA_URL = "http://grafana.test";
