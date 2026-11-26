import { QUANTITY_LABELS, QUANTITY_ORDER } from "@/features/measurements/constants";
import type { Measurement } from "@/api/schema";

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
