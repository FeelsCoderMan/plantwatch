import { deviceErrorMessage, relayFailureReason } from "@/api/errorMessages";
import {
  relaySwitchedDetailsJson,
  relaySwitchFailedDetailsJson,
  statusChangedDetailsJson,
  type AuditEvent,
} from "@/api/schema";
import { DEVICE_LABELS, STATUS_NAMES } from "@/features/devices/constants";
import { EVENT_TEXT, EVENT_TYPES, SYSTEM_ACTOR } from "@/features/events/constants";

// A described Event: the sentence, and whether it reports a problem.
export type Described = { sentence: string; problem: boolean };

// describeEvent puts an Event into words. A type, or details, this console
// doesn't recognise is said as such, never shown raw.
export function describeEvent(e: AuditEvent): Described {
  const actor = actorName(e.actor);
  const switched = detailsOf(e, EVENT_TYPES.relaySwitched, relaySwitchedDetailsJson);
  if (switched) {
    return { sentence: `${actor} turned ${switched.label} ${onOff(switched.on)}`, problem: false };
  }
  const failed = detailsOf(e, EVENT_TYPES.relaySwitchFailed, relaySwitchFailedDetailsJson);
  if (failed) {
    return {
      sentence: `${actor} tried to turn ${failed.label} ${onOff(failed.wanted)}: ${relayFailureReason(failed.error_code)}.`,
      problem: true,
    };
  }
  const status = detailsOf(e, EVENT_TYPES.deviceStatusChanged, statusChangedDetailsJson);
  if (status) {
    const device = DEVICE_LABELS[e.device] ?? e.device;
    return {
      sentence: `${device} went ${STATUS_NAMES[status.to]}${statusReason(status)}`,
      problem: isOutage(status.to),
    };
  }
  return { sentence: EVENT_TEXT.unrecognised, problem: false };
}

// detailsOf is e's details checked against schema, when e is of type.
function detailsOf<T>(
  e: AuditEvent,
  type: string,
  schema: { safeParse: (v: unknown) => { success: true; data: T } | { success: false } },
): T | undefined {
  if (e.type !== type) {
    return undefined;
  }
  const parsed = schema.safeParse(e.details);
  return parsed.success ? parsed.data : undefined;
}

// statusReason says why a Device went down; nothing when it came back, or
// when no reason is known.
function statusReason(d: { to: string; last_error: string | null }): string {
  if (!isOutage(d.to) || d.last_error === null) {
    return "";
  }
  return `: ${deviceErrorMessage(d.last_error)}`;
}

// isOutage reports whether a Device status means it isn't answering properly.
function isOutage(status: string): boolean {
  return status !== "online";
}

// actorName is how an Actor appears in a sentence.
function actorName(actor: string): string {
  return actor === SYSTEM_ACTOR ? EVENT_TEXT.system : actor;
}

function onOff(on: boolean): string {
  return on ? "on" : "off";
}
