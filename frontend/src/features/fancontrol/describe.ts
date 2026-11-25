import type { Band, FanControl } from "@/api/schema";
import { formatClock, formatValue } from "@/features/measurements/format";

// bandSentence says what Fan control does, in Auto or not.
export function bandSentence(f: FanControl): string {
  const rule = `turns on above ${celsius(f.band.upper)} and off below ${celsius(f.band.lower)}.`;
  return f.mode === "auto"
    ? `${f.fan.label} ${rule}`
    : `${f.fan.label} is switched by hand. In Auto it ${rule}`;
}

// fanSentence says the fan's confirmed state (undefined/null: not known).
export function fanSentence(label: string, on: boolean | null | undefined): string {
  if (on === null || on === undefined) {
    return `${label}'s state is unknown`;
  }
  return `${label} is ${on ? "on" : "off"}`;
}

// settingsSummary is a setting in one line: "Auto, on above 30.0 °C, off below 27.0 °C".
export function settingsSummary(modeName: string, band: Band): string {
  return `${modeName}, on above ${celsius(band.upper)}, off below ${celsius(band.lower)}`;
}

// celsius writes a temperature as the console does everywhere: tenths, °C.
export function celsius(t: number): string {
  return `${formatValue(t)} °C`;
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
