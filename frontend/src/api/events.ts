import { EVENTS_PATH } from "@/api/constants";
import { getValidated } from "@/api/http";
import { eventsJson, type AuditEvent } from "@/api/schema";

// fetchEvents asks for the newest `limit` Events, newest first.
export async function fetchEvents(
  limit: number,
  timeoutMs: number,
  signal?: AbortSignal,
): Promise<AuditEvent[]> {
  return getValidated(`${EVENTS_PATH}?limit=${String(limit)}`, eventsJson, timeoutMs, signal);
}
