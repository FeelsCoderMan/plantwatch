// The localStorage key that remembers the operator's theme choice.
export const THEME_KEY = "plantwatch-theme";

// The media query a first visit follows.
export const PREFERS_DARK = "(prefers-color-scheme: dark)";

// How long the page is marked as changing theme: a little longer than the
// colour ease (--theme-ease in tokens.css), so the ease finishes.
export const THEME_CHANGE_MS = 250;

// The switch's name for screen readers: on means the dark theme.
export const SWITCH_LABEL = "Dark theme";
