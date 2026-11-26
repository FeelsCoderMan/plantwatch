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

// The WebSocket close code the backend sends when the session expires.
export const CLOSE_SESSION_EXPIRED = 4401;

// The relay card's Channels, and switching one (POST {RELAYS_PATH}/{channel}).
export const RELAYS_PATH = "/api/relays";

// The Event log, newest first; the console shows the newest EVENTS_SHOWN.
export const EVENTS_PATH = "/api/events";
export const EVENTS_SHOWN = 50;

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

// Reconnect backoff after the live connection is lost: the first retry waits
// about RECONNECT_INITIAL_MS, each later one twice as long, up to
// RECONNECT_MAX_MS; every wait is jittered so many consoles don't retry at once.
export const RECONNECT_INITIAL_MS = 500;
export const RECONNECT_MAX_MS = 10_000;

// Milliseconds in a second, and in a minute.
export const MS_PER_SECOND = 1_000;
export const MS_PER_MINUTE = 60 * MS_PER_SECOND;

// Devices report tenths, so values show one decimal.
export const DECIMALS = 1;

// The order instrument faces appear in; Quantities not listed follow.
export const QUANTITY_ORDER: readonly string[] = ["temperature", "humidity"];

// How each known Quantity is named on screen.
export const QUANTITY_LABELS: Readonly<Record<string, string>> = {
  temperature: "Temperature",
  humidity: "Humidity",
};

// The backend's poll interval: how often new Measurements arrive, and how
// often age-based labels (Stale) are refreshed.
export const REFRESH_INTERVAL_MS = MS_PER_SECOND;

// A request slower than this counts as the backend being unreachable.
export const REQUEST_TIMEOUT_MS = 2_000;

// The status for "no valid session": the session has ended, or never began.
export const UNAUTHORIZED_STATUS = 401;

// The console's name, at the top of every screen.
export const APP_TITLE = "Plant console";

// Statuses the proxy (not the backend) answers with when it can't reach the
// backend: bad gateway, gateway timeout.
export const GATEWAY_STATUSES: readonly number[] = [502, 504];

// A Measurement older than this is Stale: three missed refreshes.
export const STALE_AFTER_MS = 3 * REFRESH_INTERVAL_MS;

// Each Device's poll success over the last 5 minutes, which the backend asks Prometheus for.
export const POLL_SUCCESS_PATH = "/api/metrics/poll-success";

// How often the console asks for it (Prometheus is the source, not the live feed).
export const POLL_SUCCESS_REFRESH_MS = 15_000;

// The Grafana dashboard's path, after the Grafana address the app is built with.
export const GRAFANA_DASHBOARD_PATH = "/d/plant-overview";

// The status for "a dependency the backend needs can't answer" (e.g. Prometheus).
export const SERVICE_UNAVAILABLE_STATUS = 503;
