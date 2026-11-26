import type { LegendEntry } from "@/components/StateLegend/StateLegend";

// What the Relays section says.
export const RELAY_TEXT = {
  turnOn: "Turn on",
  turnOff: "Turn off",
  switching: "Switching…",
  autoNote: "Fan control switches it",
} as const;

// Every state a Channel's tile can show: its word, colour and meaning (shown
// in the Relays section's explanation, in this order). Auto marks the Channel
// Fan control drives; it shows beside the Channel's own state.
export const RELAY_STATES = {
  on: { label: "On", tone: "ok", meaning: "The relay card confirmed the Channel is on." },
  off: { label: "Off", tone: "neutral", meaning: "The relay card confirmed the Channel is off." },
  unknown: {
    label: "Unknown",
    tone: "neutral",
    outline: true,
    meaning: "The relay card isn't answering, so the state can't be confirmed.",
  },
  auto: {
    label: "Auto",
    tone: "auto",
    meaning:
      "Fan control switches this Channel from the temperature. Change its Mode in Fan control's settings.",
  },
} as const satisfies Record<"on" | "off" | "unknown" | "auto", LegendEntry>;

// The Relays section's explanation button.
export const RELAY_LEGEND_TEXT = {
  name: "What the relay states mean",
  title: "Relay states",
} as const;
