import { z } from "zod";
import { CAPABILITIES } from "@/constants";

// The backend's JSON for one Measurement, checked on arrival and turned into
// the typed Measurement the UI uses. Anything else is rejected here, so no
// component ever renders a half-formed value.
const measurementJson = z
  .object({
    device: z.string().min(1),
    quantity: z.string().min(1),
    value: z.number(),
    unit: z.string(),
    measured_at: z.iso.datetime({ offset: true }),
  })
  .transform((m) => ({
    device: m.device,
    quantity: m.quantity,
    value: m.value,
    unit: m.unit,
    measuredAt: new Date(m.measured_at),
  }));

export const latestMeasurementsJson = z.array(measurementJson);

// The error codes an error answer may carry (rule 8): one object, or an array
// of them. Only the codes are kept; any other text in the body is ignored.
const problemJson = z.object({ error_code: z.string() });
export const errorCodesJson = z
  .union([problemJson, z.array(problemJson)])
  .transform((body) => (Array.isArray(body) ? body : [body]).map((p) => p.error_code));

// One message on the live WebSocket: `type` says what `data` holds. Types
// other than "measurements" are reserved for later (device status, events).
export const liveMessageJson = z.object({ type: z.string(), data: z.unknown() });

// A Device status, as the backend names it.
const deviceStatusJson = z.enum(["unknown", "online", "degraded", "offline"]);

// The backend's JSON for one Device's health; null means "not yet". A status
// this console doesn't know is rejected, never guessed at.
export const deviceHealthJson = z
  .object({
    device: z.string().min(1),
    status: deviceStatusJson,
    last_seen: z.iso.datetime({ offset: true }).nullable(),
    last_error: z.string().min(1).nullable(),
    last_error_at: z.iso.datetime({ offset: true }).nullable(),
  })
  .transform((d) => ({
    device: d.device,
    status: d.status,
    lastSeen: d.last_seen === null ? undefined : new Date(d.last_seen),
    lastError: d.last_error ?? undefined,
    lastErrorAt: d.last_error_at === null ? undefined : new Date(d.last_error_at),
  }));

export const devicesJson = z.array(deviceHealthJson);

// DeviceHealth is one Device's status, when it last answered, and its last error code.
export type DeviceHealth = z.output<typeof deviceHealthJson>;

// The backend's JSON for the signed-in session.
export const sessionJson = z
  .object({
    username: z.string().min(1),
    perms: z.array(z.string()),
    expires_at: z.iso.datetime({ offset: true }),
  })
  .transform((s) => ({
    username: s.username,
    capabilities: s.perms.filter(isCapability), // a Capability this console doesn't know grants nothing here
    expiresAt: new Date(s.expires_at),
  }));

// Capability is permission to see or do one specific thing.
export type Capability = (typeof CAPABILITIES)[number];

// isCapability reports whether s is in the catalog.
function isCapability(s: string): s is Capability {
  return (CAPABILITIES as readonly string[]).includes(s);
}

// One relay card Channel: its number, label and state; null while unknown.
export const channelJson = z
  .object({
    channel: z.number().int().min(1),
    label: z.string().min(1),
    on: z.boolean().nullable(),
  })
  .transform((c) => ({ number: c.channel, label: c.label, on: c.on }));

export const relaysJson = z.array(channelJson);

// Channel is one relay card output as the console shows it.
export type Channel = z.output<typeof channelJson>;

// One Event from the log. Its details are checked by type when it is put
// into words (describeEvent): a type this console doesn't know yet is kept.
export const auditEventJson = z
  .object({
    id: z.number().int(),
    at: z.iso.datetime({ offset: true }),
    type: z.string().min(1),
    actor: z.string(),
    device: z.string(),
    details: z.unknown(),
  })
  .transform((e) => ({ ...e, at: new Date(e.at) }));

export const eventsJson = z.array(auditEventJson);

// Each Event type's details, checked when the Event is put into words.
export const relaySwitchedDetailsJson = z.object({ label: z.string(), on: z.boolean() });
export const relaySwitchFailedDetailsJson = z.object({
  label: z.string(),
  wanted: z.boolean(),
  error_code: z.string(),
});
export const statusChangedDetailsJson = z.object({
  to: deviceStatusJson,
  last_error: z.string().nullable(),
});

// AuditEvent is one recorded happening.
export type AuditEvent = z.output<typeof auditEventJson>;

// Session is who is signed in, what they may do, and until when.
export type Session = z.output<typeof sessionJson>;

// Measurement is one timestamped value of one Quantity reported by one Device.
export type Measurement = z.output<typeof measurementJson>;
