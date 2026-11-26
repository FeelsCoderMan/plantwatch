import { MS_PER_MINUTE } from "@/lib/constants";

// Height of a Trend's plot area in CSS pixels.
export const TREND_HEIGHT_PX = 160;

// Minimum vertical space between y-axis labels: gives a Trend 2-3 labels.
export const TREND_Y_TICK_SPACE_PX = 24;

// Narrowest a Trend is drawn when its container hasn't been laid out yet.
export const TREND_MIN_WIDTH_PX = 200;

// Diameter of the dot marking the crosshair's point, in CSS pixels.
export const CURSOR_POINT_SIZE_PX = 6;

// Where the crosshair is parked to hide it: just off the plot's top-left corner.
export const OFFSCREEN_CURSOR_PX = -10;

// Characters of "HH:MM:SS" kept for time-axis labels ("HH:MM").
export const HH_MM_LENGTH = 5;

// A Trend showing less than this many seconds labels its axis HH:MM:SS, so
// two labels in the same minute don't read the same.
export const SECONDS_LABELS_BELOW_S = 300;

// Arrow keys that step the crosshair one point back or forward.
export const ARROW_STEPS: Readonly<Record<string, number>> = { ArrowLeft: -1, ArrowRight: 1 };

// The order instrument faces appear in; Quantities not listed follow.
export const QUANTITY_ORDER: readonly string[] = ["temperature", "humidity"];

// How each known Quantity is named on screen.
export const QUANTITY_LABELS: Readonly<Record<string, string>> = {
  temperature: "Temperature",
  humidity: "Humidity",
};

// indexOf's answer for "not in the list".
export const NOT_FOUND = -1;

// The shortest time range a drag selects, and how far ← / → move or resize it.
export const MIN_SELECTION_MS = 10_000;
export const SELECTION_STEP_MS = 10_000;

// What ← / → select on the overview when nothing is selected: the last minute.
export const KEY_SELECTION_MS = MS_PER_MINUTE;

// The overview's drawing space: lines are drawn in a 1000 × 100 box that
// stretches to the strip, inset from its top and bottom by OVERVIEW_INSET.
export const OVERVIEW_WIDTH = 1000;
export const OVERVIEW_HEIGHT = 100;
export const OVERVIEW_INSET = 5;

// A drag on a Trend narrower than this (CSS px) is a click, not a selection.
export const MIN_DRAG_PX = 3;

// What the time-range overview says.
export const RANGE_TEXT = {
  heading: "Time range",
  live: (minutes: number) => `Live: the last ${String(minutes)} minutes`,
  paused: (from: string, to: string) => `Paused: ${from} to ${to}`,
  backToLive: "Back to live",
  help: "Drag across the strip, or across a Trend, to look at part of it. Double-click to go back to live.",
  start: "Start of the time range",
  end: "End of the time range",
} as const;
