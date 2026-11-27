// How each known Device is named on screen; others show their own name.
export const DEVICE_LABELS: Readonly<Record<string, string>> = {
  sensor: "Sensor",
  relay_card: "Relay card",
};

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
export const APP_TITLE = "Control Room";

// The tablet size limit as a media query, for layouts that change in code,
// not only in CSS; the same width as --below-tablet in src/styles/sizes.css.
export const BELOW_TABLET = "(max-width: 40rem)";
