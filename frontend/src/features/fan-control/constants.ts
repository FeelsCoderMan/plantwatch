import type { FanControl } from "@/api/schema";
import type { BadgeState } from "@/components/StateBadge/StateBadge";
import type { LegendEntry } from "@/components/StateLegend/StateLegend";
import { FAN_MODE_NAMES } from "@/lib/constants";

// The gauge's scale: the Sensor's specified range, °C.
export const SCALE_MIN = 18;
export const SCALE_MAX = 35;

// What the Fan control section says.
export const FAN_CONTROL_TEXT = {
  heading: "Fan control",
  holding: "Holding: no fresh temperature.",
  dialogTitle: "Fan control settings",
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

// Every Mode, and Holding, for the fan's label: its word, colour and meaning
// (shown in Fan control's explanation, in this order).
export function modeStates(fan: string) {
  return {
    auto: {
      label: FAN_MODE_NAMES.auto,
      tone: "auto",
      meaning: `Fan control switches ${fan} from the temperature: on above the upper value, off below the lower one.`,
    },
    manual: {
      label: FAN_MODE_NAMES.manual,
      tone: "neutral",
      meaning: `Fan control does nothing; people switch ${fan} in Relays.`,
    },
    holding: {
      label: "Holding",
      tone: "caution",
      meaning: "There is no fresh temperature, so Fan control waits and changes nothing.",
    },
  } as const satisfies Record<FanControl["mode"] | "holding", LegendEntry>;
}

// How the fan's confirmed state looks (its word is a sentence: "Fan 1 is on").
export const FAN_STATE_LOOKS = {
  on: { tone: "ok" },
  off: { tone: "neutral" },
  unknown: { tone: "neutral", outline: true },
} as const satisfies Record<"on" | "off" | "unknown", Omit<BadgeState, "label">>;

// Fan control's explanation button.
export const MODE_LEGEND_TEXT = {
  name: "What Fan control's modes mean",
  title: "Fan control modes",
} as const;
