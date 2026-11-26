// Where the latest Measurements are served (same origin; nginx proxies /api).
export const LATEST_MEASUREMENTS_PATH = "/api/measurements/latest";

// Where Measurement history is served: ?from=&to= (RFC 3339), oldest first.
export const MEASUREMENT_HISTORY_PATH = "/api/measurements";

// Where live updates are pushed: a WebSocket, same origin (nginx proxies it).
export const LIVE_PATH = "/api/ws";

// The session endpoints: sign in, sign out, and "who is signed in".
export const LOGIN_PATH = "/api/auth/login";
export const LOGOUT_PATH = "/api/auth/logout";
export const ME_PATH = "/api/auth/me";

// The relay card's Channels, and switching one (POST {RELAYS_PATH}/{channel}).
export const RELAYS_PATH = "/api/relays";

// The Event log, newest first; the console shows the newest EVENTS_SHOWN.
export const EVENTS_PATH = "/api/events";

// The Capability catalog, as the backend issues it.
export const CAPABILITIES = [
  "read:sensor",
  "read:relay",
  "read:thermocouple",
  "read:fan_speed",
  "read:events",
  "read:device_status",
  "write:relay",
  "write:fan_speed",
  "write:thresholds",
  "write:reset",
] as const;

// Where every Device's health is served.
export const DEVICES_PATH = "/api/devices";

// The live message types this console reads: a batch of Measurements, and
// one Device's health after its status changed.
export const LIVE_TYPE_MEASUREMENTS = "measurements";
export const LIVE_TYPE_DEVICE_STATUS = "device_status";
export const LIVE_TYPE_RELAY_STATES = "relay_states";
export const LIVE_TYPE_EVENT = "event";
export const LIVE_TYPE_FAN_CONTROL = "fan_control";

// Fan control's settings (GET, and PUT to change them).
export const FAN_CONTROL_PATH = "/api/fan-control";

// The status for "no valid session": the session has ended, or never began.
export const UNAUTHORIZED_STATUS = 401;

// Statuses the proxy (not the backend) answers with when it can't reach the
// backend: bad gateway, gateway timeout.
export const GATEWAY_STATUSES: readonly number[] = [502, 504];

// Each Device's poll success over the last 5 minutes, which the backend asks Prometheus for.
export const POLL_SUCCESS_PATH = "/api/metrics/poll-success";
