import { z } from "zod";
import { CAPABILITIES } from "@/api/constants";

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

// The problems an error answer may carry (rule 8): one object, or an array
// of them, each an error code and, for an input, the field it is about. Any
// other text in the body is ignored.
const problemJson = z.object({ field: z.string().optional(), error_code: z.string() });
export const problemsJson = z
  .union([problemJson, z.array(problemJson)])
  .transform((body) =>
    (Array.isArray(body) ? body : [body]).map((p) => ({ field: p.field, code: p.error_code })),
  );

export type Problem = z.output<typeof problemsJson>[number];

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
export const fanAutoSwitchedDetailsJson = z.object({
  rule: z.string().optional(), // absent from Events recorded before rules had ids
  label: z.string(),
  on: z.boolean(),
  temperature: z.number(),
  threshold: z.number(),
});
// Fan control's Modes: Auto (it drives the fan) or Manual (only people do).
export const fanModeJson = z.enum(["auto", "manual"]);

const fanSettingsJson = z.object({
  mode: fanModeJson,
  lower: z.number(),
  upper: z.number(),
});
export const fanControlChangedDetailsJson = z.object({
  rule: z.string().optional(), // as above
  from: fanSettingsJson,
  to: fanSettingsJson,
});
export type FanSettingsDetails = z.output<typeof fanSettingsJson>;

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

// One fan Channel a Fan control rule drives.
const fanChannelJson = z.object({ channel: z.number().int().min(1), label: z.string().min(1) });

// One Fan control rule's settings, with the fan Channels it drives; who
// saved them last and when are null until the first save.
export const fanControlJson = z
  .object({
    rule: z.string().min(1),
    channels: z.tuple([fanChannelJson], fanChannelJson), // at least one
    mode: fanModeJson,
    lower: z.number(),
    upper: z.number(),
    version: z.number().int().min(0),
    updated_by: z.string().nullable(),
    updated_at: z.iso.datetime({ offset: true }).nullable(),
  })
  .transform((f) => ({
    rule: f.rule,
    fans: fansOf(f.channels),
    mode: f.mode,
    band: { lower: f.lower, upper: f.upper },
    version: f.version,
    updatedBy: f.updated_by,
    updatedAt: f.updated_at === null ? null : new Date(f.updated_at),
  }));

// fansOf names a rule's Channels as fans, keeping that there is at least one.
function fansOf([first, ...rest]: [FanChannelJson, ...FanChannelJson[]]): [Fan, ...Fan[]] {
  return [fanOf(first), ...rest.map(fanOf)];
}

function fanOf(c: FanChannelJson): Fan {
  return { number: c.channel, label: c.label };
}

type FanChannelJson = z.output<typeof fanChannelJson>;
type Fan = { number: number; label: string };

// GET /api/fan-control: every rule, in configured order.
export const fanControlsJson = z.array(fanControlJson);

export type FanControl = z.output<typeof fanControlJson>;
export type FanMode = FanControl["mode"];
export type Band = FanControl["band"];

// Each Device's share of Polls answered over the last 5 minutes, as
// Prometheus computes it; null while it has no number.
export const pollSuccessJson = z.array(
  z.object({ device: z.string().min(1), ratio: z.number().min(0).max(1).nullable() }),
);

export type PollSuccess = z.output<typeof pollSuccessJson>;

// The capability groups the Admin panel shows, in order.
export const capabilityGroupJson = z.enum(["see", "control", "users"]);
export type CapabilityGroup = z.output<typeof capabilityGroupJson>;

// The identity service's catalog: every capability (plain label, group) and
// the presets, in catalog order.
export const catalogJson = z
  .object({
    capabilities: z.array(
      z.object({
        capability: z.string().min(1),
        label: z.string().min(1),
        group: capabilityGroupJson,
      }),
    ),
    presets: z.array(
      z.object({
        preset: z.string().min(1),
        label: z.string().min(1),
        capabilities: z.array(z.string().min(1)),
      }),
    ),
  })
  .transform((c) => ({
    capabilities: c.capabilities,
    presets: c.presets.map((p) => ({ id: p.preset, label: p.label, capabilities: p.capabilities })),
  }));

// Catalog is what can be granted, and the presets that grant several at once.
export type Catalog = z.output<typeof catalogJson>;

// One user as the Admin panel sees it; version goes up with every change to
// what they hold (a save sends the version it began from).
export const userAccountJson = z.object({
  username: z.string().min(1),
  active: z.boolean(),
  capabilities: z.array(z.string().min(1)),
  version: z.number().int().min(0),
});

export const userAccountsJson = z.array(userAccountJson);

export type UserAccount = z.output<typeof userAccountJson>;

// One line of a user's history: when (the exact text too, the next page's
// cursor), what, by whom (null: no one, the install), and which capability.
export const historyEntryJson = z
  .object({
    at: z.iso.datetime({ offset: true }),
    kind: z.string().min(1),
    by: z.string().min(1).nullable(),
    capability: z.string().min(1).nullable(),
  })
  .transform((e) => ({
    at: new Date(e.at),
    cursor: e.at,
    kind: e.kind,
    by: e.by,
    capability: e.capability,
  }));

export const historyJson = z.array(historyEntryJson);

export type HistoryEntry = z.output<typeof historyEntryJson>;
