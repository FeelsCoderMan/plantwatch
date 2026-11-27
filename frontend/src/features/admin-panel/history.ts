import type { Catalog, HistoryEntry } from "@/api/schema";
import { HISTORY_KINDS, HISTORY_TEXT } from "@/features/admin-panel/constants";
import { hasAny } from "@/features/admin-panel/describe";

// A history line: when, and what happened in words.
export type HistoryLine = { key: string; at: Date; sentence: string };

// HistoryKind is a kind of history entry this console puts into words.
type HistoryKind = (typeof HISTORY_KINDS)[keyof typeof HISTORY_KINDS];

// DESCRIBERS is one sentence per kind, after the actor (a registry: the
// compiler fails if a kind has none). capabilities are the plain labels of
// the line's grants or revokes, already joined.
const DESCRIBERS = {
  [HISTORY_KINDS.created]: () => HISTORY_TEXT.created,
  [HISTORY_KINDS.granted]: (capabilities: string) => `${HISTORY_TEXT.granted} ${capabilities}`,
  [HISTORY_KINDS.revoked]: (capabilities: string) => `${HISTORY_TEXT.revoked} ${capabilities}`,
  [HISTORY_KINDS.deactivated]: () => HISTORY_TEXT.deactivated,
  [HISTORY_KINDS.reactivated]: () => HISTORY_TEXT.reactivated,
  [HISTORY_KINDS.passwordReset]: () => HISTORY_TEXT.passwordReset,
} satisfies Record<HistoryKind, (capabilities: string) => string>;

// historyLines puts a user's history into sentences, newest first. Entries
// by the same person, at the same moment, of the same kind (one save's
// grants, say) become one sentence; a kind this console doesn't know is said
// as such, never shown raw.
export function historyLines(entries: readonly HistoryEntry[], catalog: Catalog): HistoryLine[] {
  return groupsOf(entries).map((group) => {
    const first = headOf(group);
    const describe = describerOf(first.kind);
    if (!describe) {
      return { key: keyOf(first), at: first.at, sentence: HISTORY_TEXT.unrecognised };
    }
    const what = describe(joined(group.map((e) => labelOf(e.capability, catalog))));
    const sentence = first.by === null ? `${HISTORY_TEXT.noOne}: ${what}` : `${first.by} ${what}`;
    return { key: keyOf(first), at: first.at, sentence };
  });
}

type Group = [HistoryEntry, ...HistoryEntry[]];

// groupsOf gathers neighbouring entries of one save: same actor, moment and kind.
function groupsOf(entries: readonly HistoryEntry[]): Group[] {
  const groups: Group[] = [];
  for (const e of entries) {
    const last = groups.at(-1);
    if (last && isSameSave(headOf(last), e)) {
      last.push(e);
    } else {
      groups.push([e]);
    }
  }
  return groups;
}

function isSameSave(a: HistoryEntry, b: HistoryEntry): boolean {
  return a.by === b.by && a.cursor === b.cursor && a.kind === b.kind;
}

function describerOf(kind: string): ((capabilities: string) => string) | undefined {
  return Object.hasOwn(DESCRIBERS, kind) ? DESCRIBERS[kind as HistoryKind] : undefined;
}

// labelOf is a capability's plain label (its name, if the catalog lacks it).
function labelOf(capability: string | null, catalog: Catalog): string {
  if (capability === null) {
    return "";
  }
  return catalog.capabilities.find((c) => c.capability === capability)?.label ?? capability;
}

// joined lists names as a sentence does: "A", "A and B", "A, B and C".
function joined(names: readonly string[]): string {
  const { rest, last } = splitLast(names);
  return hasAny(rest) ? `${rest.join(", ")} ${HISTORY_TEXT.and} ${last}` : last;
}

// splitLast is every name but the last, and the last ("" for none).
function splitLast(names: readonly string[]): { rest: readonly string[]; last: string } {
  return { rest: names.slice(0, -1), last: names.at(-1) ?? "" };
}

// headOf is a group's first entry (a group is never empty).
function headOf(group: Group): HistoryEntry {
  return group[0];
}

function keyOf(e: HistoryEntry): string {
  return `${e.cursor}-${e.kind}-${e.capability ?? ""}`;
}
