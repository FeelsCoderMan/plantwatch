// What a dialog's focus can land on: its fields, buttons and links.
export const FOCUSABLE = "input, select, textarea, button, [href], [tabindex]:not([tabindex='-1'])";

// What the state explanation dialogs say.
export const LEGEND_TEXT = {
  close: "Close",
  mark: "i", // the button's visible mark; its accessible name says what it explains
} as const;
