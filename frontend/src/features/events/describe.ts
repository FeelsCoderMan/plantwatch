import { deviceErrorMessage, relayFailureReason } from "@/api/errorMessages";
import type { z } from "zod";
import {
  fanAutoSwitchedDetailsJson,
  fanControlChangedDetailsJson,
  relaySwitchedDetailsJson,
  type FanSettingsDetails,
  relaySwitchFailedDetailsJson,
  statusChangedDetailsJson,
  type AuditEvent,
} from "@/api/schema";
import { FAN_MODE_NAMES } from "@/lib/constants";
import { celsius, deviceLabel, formatValue } from "@/lib/format";
import { EVENT_TEXT, EVENT_TYPES, STATUS_NAMES, SYSTEM_ACTOR } from "@/features/events/constants";

// A described Event: the sentence, and whether it reports a problem.
export type Described = { sentence: string; problem: boolean };

// EventType is an Event type this console puts into words.
type EventType = (typeof EVENT_TYPES)[keyof typeof EVENT_TYPES];

// Describer is how one Event type is put into words: its details' schema,
// and the sentence once they check out.
type Describer<D> = {
  details: z.ZodType<D>;
  describe: (e: AuditEvent, d: D, actor: string) => Described;
};

// describer pairs a details schema with its sentence, keeping their types tied.
function describer<D>(details: z.ZodType<D>, describe: Describer<D>["describe"]): Describer<D> {
  return { details, describe };
}

// DESCRIBERS is one describer per Event type (a registry: the compiler fails
// if an Event type has none). A new Event type is one entry here.
export const DESCRIBERS = {
  [EVENT_TYPES.relaySwitched]: describer(relaySwitchedDetailsJson, (_e, d, actor) => ({
    sentence: `${actor} turned ${d.label} ${onOff(d.on)}`,
    problem: false,
  })),
  [EVENT_TYPES.relaySwitchFailed]: describer(relaySwitchFailedDetailsJson, (_e, d, actor) => ({
    sentence: `${actor} tried to turn ${d.label} ${onOff(d.wanted)}: ${relayFailureReason(d.error_code)}.`,
    problem: true,
  })),
  [EVENT_TYPES.fanAutoSwitched]: describer(fanAutoSwitchedDetailsJson, (_e, d, actor) => ({
    sentence: `${actor} turned ${d.label} ${onOff(d.on)}: ${celsius(d.temperature)} ${d.on ? "rose above" : "fell below"} ${celsius(d.threshold)}`,
    problem: false,
  })),
  [EVENT_TYPES.fanControlChanged]: describer(fanControlChangedDetailsJson, (_e, d, actor) => ({
    sentence: `${actor} changed Fan control: ${changes(d.from, d.to)}`,
    problem: false,
  })),
  [EVENT_TYPES.deviceStatusChanged]: describer(statusChangedDetailsJson, (e, d) => ({
    sentence: `${deviceLabel(e.device)} went ${STATUS_NAMES[d.to]}${statusReason(d)}`,
    problem: isOutage(d.to),
  })),
} satisfies Record<EventType, object>; // every Event type has an entry; describer() types each one

// describeEvent puts an Event into words with its type's describer. A type,
// or details, this console doesn't recognise is said as such, never shown raw.
export function describeEvent(e: AuditEvent): Described {
  if (!isDescribed(e.type)) {
    return unrecognised();
  }
  const { details, describe } = DESCRIBERS[e.type] as Describer<unknown>;
  const parsed = details.safeParse(e.details);
  return parsed.success ? describe(e, parsed.data, actorName(e.actor)) : unrecognised();
}

// isDescribed reports whether type has a describer.
function isDescribed(type: string): type is EventType {
  return Object.hasOwn(DESCRIBERS, type);
}

// unrecognised is what an Event this console can't put into words says.
function unrecognised(): Described {
  return { sentence: EVENT_TEXT.unrecognised, problem: false };
}

// changes lists what a Fan control change changed: Mode, Band, or both.
function changes(from: FanSettingsDetails, to: FanSettingsDetails): string {
  const parts: string[] = [];
  if (from.mode !== to.mode) {
    parts.push(`Mode ${FAN_MODE_NAMES[from.mode]} → ${FAN_MODE_NAMES[to.mode]}`);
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
