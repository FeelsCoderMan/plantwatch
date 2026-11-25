// The gauge's scale: the Sensor's specified range, °C.
export const SCALE_MIN = 18;
export const SCALE_MAX = 35;

// What the Fan control section says.
export const FAN_CONTROL_TEXT = {
  heading: "Fan control",
  modes: { auto: "Auto", manual: "Manual" },
  holding: "Holding: no fresh temperature.",
  change: "Change settings",
  save: "Save changes",
  saving: "Saving…",
  cancel: "Cancel",
  mode: "Mode",
  upper: "Turn on above",
  lower: "Turn off below",
} as const;

// The confirmation asked when a save was based on settings someone has since
// changed (409 settings_changed).
export const OVERWRITE_TEXT = {
  title: "Fan control was changed while you were editing",
  someone: "Someone",
  isNow: "It is now:",
  yours: "Your changes:",
  question: "Save your changes over theirs?",
  saveMine: "Save my changes",
  keepTheirs: "Keep their changes",
} as const;

// The error code for a save based on settings someone has since changed.
export const SETTINGS_CHANGED = "settings_changed";

// The form's fields, as the backend names them.
export const FIELDS = { lower: "lower", upper: "upper" } as const;
