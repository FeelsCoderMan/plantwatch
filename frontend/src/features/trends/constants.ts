// Characters of "HH:MM:SS" kept for time-axis labels ("HH:MM").
export const HH_MM_LENGTH = 5;

// Arrow keys that step the crosshair one point back or forward.
export const ARROW_STEPS: Readonly<Record<string, number>> = { ArrowLeft: -1, ArrowRight: 1 };

// Where a line break is placed: just after the point that starts a gap, in seconds.
export const BREAK_OFFSET_S = 0.001;
