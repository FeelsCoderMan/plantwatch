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
