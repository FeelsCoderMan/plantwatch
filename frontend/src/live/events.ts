import { EVENTS_SHOWN } from "@/live/constants";
import type { AuditEvent } from "@/api/schema";

// withEvents merges Events into the list the console holds: each once (by
// id), newest first, the newest EVENTS_SHOWN only.
export function withEvents(held: AuditEvent[], incoming: AuditEvent[]): AuditEvent[] {
  const byID = new Map<number, AuditEvent>();
  for (const e of [...held, ...incoming]) {
    byID.set(e.id, e);
  }
  return [...byID.values()].sort(newestFirst).slice(0, EVENTS_SHOWN);
}

// newestFirst orders Events by time, then by id, newest first.
function newestFirst(a: AuditEvent, b: AuditEvent): number {
  return b.at.getTime() - a.at.getTime() || b.id - a.id;
}
