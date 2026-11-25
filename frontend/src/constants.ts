// Where the latest Measurements are served (same origin; nginx proxies /api).
export const LATEST_MEASUREMENTS_PATH = "/api/measurements/latest";

// Where Measurement history is served: ?from=&to= (RFC 3339), oldest first.
export const MEASUREMENT_HISTORY_PATH = "/api/measurements";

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

// How often the console asks for the latest Measurements: the backend's poll interval.
export const REFRESH_INTERVAL_MS = MS_PER_SECOND;

// A request slower than this counts as the backend being unreachable.
export const REQUEST_TIMEOUT_MS = 2_000;

// Statuses the proxy (not the backend) answers with when it can't reach the
// backend: bad gateway, gateway timeout.
export const GATEWAY_STATUSES: readonly number[] = [502, 504];

// A Measurement older than this is Stale: three missed refreshes.
export const STALE_AFTER_MS = 3 * REFRESH_INTERVAL_MS;
