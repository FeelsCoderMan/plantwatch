import type { z } from "zod";
import {
  LIVE_PATH,
  LIVE_TYPE_DEVICE_STATUS,
  LIVE_TYPE_EVENT,
  LIVE_TYPE_FAN_CONTROL,
  LIVE_TYPE_MEASUREMENTS,
  LIVE_TYPE_RELAY_STATES,
} from "@/api/constants";
import { UnreadableAnswerError } from "@/api/errors";
import {
  latestMeasurementsJson,
  liveMessageJson,
  auditEventJson,
  deviceHealthJson,
  fanControlJson,
  relaysJson,
  type AuditEvent,
  type Channel,
  type DeviceHealth,
  type FanControl,
  type Measurement,
} from "@/api/schema";

// liveUrl is the live WebSocket's address: same origin as the page, ws or wss to match.
export function liveUrl(): URL {
  const url = new URL(LIVE_PATH, window.location.origin);
  url.protocol = isSecurePage(url) ? "wss:" : "ws:";
  return url;
}

// LiveMessage is one validated live message this console uses.
export type LiveMessage =
  | { type: "measurements"; measurements: Measurement[] }
  | { type: "device_status"; device: DeviceHealth }
  | { type: "relay_states"; channels: Channel[] }
  | { type: "event"; event: AuditEvent }
  | { type: "fan_control"; fanControl: FanControl };

// MESSAGES is how each live message type this console uses is read: its
// data's schema, and the message it becomes (a parser table: the compiler
// fails if a LiveMessage type is missing).
const MESSAGES = {
  [LIVE_TYPE_MEASUREMENTS]: (data) => ({
    type: LIVE_TYPE_MEASUREMENTS,
    measurements: validated(latestMeasurementsJson, data),
  }),
  [LIVE_TYPE_DEVICE_STATUS]: (data) => ({
    type: LIVE_TYPE_DEVICE_STATUS,
    device: validated(deviceHealthJson, data),
  }),
  [LIVE_TYPE_RELAY_STATES]: (data) => ({
    type: LIVE_TYPE_RELAY_STATES,
    channels: validated(relaysJson, data),
  }),
  [LIVE_TYPE_EVENT]: (data) => ({ type: LIVE_TYPE_EVENT, event: validated(auditEventJson, data) }),
  [LIVE_TYPE_FAN_CONTROL]: (data) => ({
    type: LIVE_TYPE_FAN_CONTROL,
    fanControl: validated(fanControlJson, data),
  }),
} satisfies { [T in LiveMessage["type"]]: (data: unknown) => Extract<LiveMessage, { type: T }> };

// readLiveMessage validates one live message. It returns undefined for a
// message type this console doesn't use yet. A malformed message is an
// UnreadableAnswerError.
export function readLiveMessage(raw: unknown): LiveMessage | undefined {
  const message = liveMessageJson.safeParse(parseJson(raw));
  if (!message.success) {
    throw new UnreadableAnswerError({ cause: message.error });
  }
  const { type, data } = message.data;
  return isUsed(type) ? MESSAGES[type](data) : undefined;
}

// isUsed reports whether this console reads messages of type.
function isUsed(type: string): type is LiveMessage["type"] {
  return Object.hasOwn(MESSAGES, type);
}

// validated checks data against schema; a mismatch is unreadable.
function validated<T>(schema: z.ZodType<T>, data: unknown): T {
  const parsed = schema.safeParse(data);
  if (!parsed.success) {
    throw new UnreadableAnswerError({ cause: parsed.error });
  }
  return parsed.data;
}

function isSecurePage(url: URL): boolean {
  return url.protocol === "https:";
}

// parseJson reads a text frame; anything else (binary, bad JSON) is unreadable.
function parseJson(raw: unknown): unknown {
  if (typeof raw !== "string") {
    throw new UnreadableAnswerError();
  }
  try {
    return JSON.parse(raw);
  } catch (cause) {
    throw new UnreadableAnswerError({ cause });
  }
}
