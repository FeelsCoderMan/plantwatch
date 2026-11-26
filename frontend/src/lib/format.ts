import { DECIMALS, QUANTITY_LABELS, QUANTITY_ORDER } from "@/constants";
import type { Measurement } from "@/api/schema";

const clockFormat = new Intl.DateTimeFormat(undefined, {
  hour: "2-digit",
  minute: "2-digit",
  second: "2-digit",
  hourCycle: "h23",
});

// formatValue renders a value the way Devices report it: tenths.
export function formatValue(value: number): string {
  return value.toFixed(DECIMALS);
}

// formatClock renders a moment as a 24-hour wall-clock time, e.g. 10:42:06.
export function formatClock(moment: Date): string {
  return clockFormat.format(moment);
}

// celsius writes a temperature as the console does everywhere: tenths, °C.
export function celsius(t: number): string {
  return `${formatValue(t)} °C`;
}

// quantityLabel names a Quantity for people; unknown ones are capitalised as-is.
export function quantityLabel(quantity: string): string {
  return QUANTITY_LABELS[quantity] ?? quantity.charAt(0).toUpperCase() + quantity.slice(1);
}

// inDisplayOrder sorts Measurements by the declared Quantity order; unknown
// Quantities follow, alphabetically.
export function inDisplayOrder(measurements: Measurement[]): Measurement[] {
  return [...measurements].sort(
    (a, b) => rank(a.quantity) - rank(b.quantity) || a.quantity.localeCompare(b.quantity),
  );
}

function rank(quantity: string): number {
  const position = QUANTITY_ORDER.indexOf(quantity);
  return position === NOT_FOUND ? QUANTITY_ORDER.length : position;
}

const NOT_FOUND = -1;
