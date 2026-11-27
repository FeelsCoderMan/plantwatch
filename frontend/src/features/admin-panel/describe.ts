import type { Catalog, HistoryEntry } from "@/api/schema";
import { ADMIN_TEXT } from "@/features/admin-panel/constants";
import { formatClock } from "@/lib/format";

// changesText counts unsaved changes in words: "1 unsaved change", "3 unsaved changes".
export function changesText(count: number): string {
  return `${String(count)} ${count === 1 ? ADMIN_TEXT.change : ADMIN_TEXT.changes}`;
}

// discardQuestion asks before unsaved changes are thrown away.
export function discardQuestion(count: number): string {
  return `${ADMIN_TEXT.discard} ${changesText(count)}?`;
}

// overwriteTitle names whose capabilities someone else changed meanwhile.
export function overwriteTitle(username: string): string {
  return `${username} ${ADMIN_TEXT.wasChanged}`;
}

// capabilitiesSummary is a set of capabilities in words, in catalog order:
// "See sensor readings, Switch relays", or "Nothing".
export function capabilitiesSummary(catalog: Catalog, capabilities: readonly string[]): string {
  const labels = catalog.capabilities
    .filter((c) => capabilities.includes(c.capability))
    .map((c) => c.label);
  return listOrNothing(labels);
}

// changedBy says who made a user's latest change and when: "admin2 changed
// it at 10:40:00"; someone stands in when the history doesn't say.
export function changedBy(latest: HistoryEntry | undefined, someone: string): string {
  if (!latest) {
    return `${someone} ${ADMIN_TEXT.changedIt}`;
  }
  return `${latest.by ?? someone} ${ADMIN_TEXT.changedIt} ${ADMIN_TEXT.at} ${formatClock(latest.at)}`;
}

// listOrNothing lists names with commas, or says Nothing when there are none.
export function listOrNothing(names: readonly string[]): string {
  return hasAny(names) ? names.join(", ") : ADMIN_TEXT.nothing;
}

// hasAny reports whether a list holds anything (a reason, a name).
export function hasAny(items: readonly unknown[]): boolean {
  return items.length > 0;
}
