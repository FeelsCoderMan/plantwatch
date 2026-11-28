import type { Band, FanControl, FanMode } from "@/api/schema";
import { FAN_MODE_NAMES } from "@/lib/constants";
import { celsius, formatClock } from "@/lib/format";

type Fan = FanControl["fans"][number];

// primaryFan is the first fan a rule drives: the one its panel shows until
// the console shows every fan of a rule. Every rule drives one.
export function primaryFan(f: FanControl): Fan {
  return f.fans[0];
}

// bandSentence says what a Fan control rule does, in Auto or not.
export function bandSentence(f: FanControl): string {
  const label = primaryFan(f).label;
  const rule = `turns on above ${celsius(f.band.upper)} and off below ${celsius(f.band.lower)}.`;
  return f.mode === "auto"
    ? `${label} ${rule}`
    : `${label} is switched by hand. In Auto it ${rule}`;
}

// fanSentence says the fan's confirmed state (undefined/null: not known).
export function fanSentence(label: string, on: boolean | null | undefined): string {
  if (on === null || on === undefined) {
    return `${label}'s state is unknown`;
  }
  return `${label} is ${on ? "on" : "off"}`;
}

// settingsSummary is a setting in one line: "Auto, on above 30.0 °C, off below 27.0 °C".
export function settingsSummary(s: { mode: FanMode; band: Band }): string {
  return `${FAN_MODE_NAMES[s.mode]}, on above ${celsius(s.band.upper)}, off below ${celsius(s.band.lower)}`;
}

// gaugeLabel says what the gauge shows, for screen readers.
export function gaugeLabel(band: Band, temperature: number | undefined): string {
  const range = `${celsius(band.lower)} to ${celsius(band.upper)}`;
  return temperature === undefined
    ? `No temperature yet. Band ${range}.`
    : `Temperature ${celsius(temperature)}, ${whereIs(temperature, band)} (${range}).`;
}

// changedBy says who changed the settings and when: "operator2 changed it at 10:42:06".
export function changedBy(f: FanControl, someone: string): string {
  const when = f.updatedAt ? ` at ${formatClock(f.updatedAt)}` : "";
  return `${f.updatedBy ?? someone} changed it${when}`;
}

// whereIs says where t lies against the Band, for screen readers.
function whereIs(t: number, band: Band): string {
  if (t > band.upper) {
    return "above the Band";
  }
  if (t < band.lower) {
    return "below the Band";
  }
  return "inside the Band";
}
