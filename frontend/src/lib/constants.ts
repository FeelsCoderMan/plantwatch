// How each known Device is named on screen; others show their own name.
export const DEVICE_LABELS: Readonly<Record<string, string>> = {
  sensor: "Sensor",
  relay_card: "Relay card",
};

// How a Device status is named inside a sentence (e.g. an Event's).
export const STATUS_NAMES = {
  unknown: "Unknown",
  online: "Online",
  degraded: "Degraded",
  offline: "Offline",
} as const;

// How Fan control's Modes are named on screen.
export const FAN_MODE_NAMES = { auto: "Auto", manual: "Manual" } as const;

// The localStorage key that remembers the operator's theme choice.
export const THEME_KEY = "plantwatch-theme";

// The media query a first visit follows.
export const PREFERS_DARK = "(prefers-color-scheme: dark)";

// How long the page is marked as changing theme: a little longer than the
// colour ease (--theme-ease in tokens.css), so the ease finishes.
export const THEME_CHANGE_MS = 250;

// Milliseconds in a second, and in a minute.
export const MS_PER_SECOND = 1_000;
export const MS_PER_MINUTE = 60 * MS_PER_SECOND;

// Devices report tenths, so values show one decimal.
export const DECIMALS = 1;

// The console's name, at the top of every screen.
export const APP_TITLE = "Plant console";
