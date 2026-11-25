import { deviceErrorMessage, relayFailureReason } from "@/api/errorMessages";
import {
  fanAutoSwitchedDetailsJson,
  fanControlChangedDetailsJson,
  relaySwitchedDetailsJson,
  type FanSettingsDetails,
  relaySwitchFailedDetailsJson,
  statusChangedDetailsJson,
  type AuditEvent,
} from "@/api/schema";
import { DEVICE_LABELS, STATUS_NAMES } from "@/features/devices/constants";
import { FAN_CONTROL_TEXT } from "@/features/fancontrol/constants";
import { celsius } from "@/features/fancontrol/describe";
import { formatValue } from "@/features/measurements/format";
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
  const auto = detailsOf(e, EVENT_TYPES.fanAutoSwitched, fanAutoSwitchedDetailsJson);
  if (auto) {
    const crossed = auto.on ? "rose above" : "fell below";
    return {
      sentence: `${actor} turned ${auto.label} ${onOff(auto.on)}: ${celsius(auto.temperature)} ${crossed} ${celsius(auto.threshold)}`,
      problem: false,
    };
  }
  const changed = detailsOf(e, EVENT_TYPES.fanControlChanged, fanControlChangedDetailsJson);
  if (changed) {
    return {
      sentence: `${actor} changed Fan control: ${changes(changed.from, changed.to)}`,
      problem: false,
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

// changes lists what a Fan control change changed: Mode, Band, or both.
function changes(from: FanSettingsDetails, to: FanSettingsDetails): string {
  const parts: string[] = [];
  if (from.mode !== to.mode) {
    parts.push(`Mode ${FAN_CONTROL_TEXT.modes[from.mode]} → ${FAN_CONTROL_TEXT.modes[to.mode]}`);
  }
  if (isBandChanged(from, to)) {
    parts.push(`Band ${bandRange(from)} → ${bandRange(to)}`);
  }
  return parts.join(", ");
}

// isBandChanged reports whether either threshold changed.
function isBandChanged(from: FanSettingsDetails, to: FanSettingsDetails): boolean {
  return from.lower !== to.lower || from.upper !== to.upper;
}

// bandRange writes a Band as "27.0–30.0 °C".
function bandRange(s: FanSettingsDetails): string {
  return `${formatValue(s.lower)}–${celsius(s.upper)}`;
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
