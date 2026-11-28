import { describe, expect, it } from "vitest";
import type { LiveMessage } from "@/api/live";
import {
  auditEventJson,
  deviceHealthJson,
  fanControlJson,
  latestMeasurementsJson,
  relaysJson,
} from "@/api/schema";
import { applyMessage, initialState, type LiveState } from "@/live/state";

// The live state's reducer, one case per message type: what a push changes,
// and what it leaves alone. Fixtures are wire JSON parsed by the real schemas.
const now = new Date("2026-11-26T12:00:00Z");
const windowMs = 10 * 60_000;
const at = { now, windowMs };

const measurements = (...rows: [string, number, string][]) =>
  latestMeasurementsJson.parse(
    rows.map(([quantity, value, measuredAt]) => ({
      device: "sensor",
      quantity,
      value,
      unit: "°C",
      measured_at: measuredAt,
    })),
  );
const health = (device: string, status: string) =>
  deviceHealthJson.parse({
    device,
    status,
    last_seen: null,
    last_error: null,
    last_error_at: null,
  });
const fanControl = (version: number, upper: number, rule = "fan-1") =>
  fanControlJson.parse({
    rule,
    channels: [{ channel: 1, label: "Fan 1" }],
    mode: "auto",
    lower: 27,
    upper,
    version,
    updated_by: null,
    updated_at: null,
  });
const event = (id: number, atTime: string) =>
  auditEventJson.parse({
    id,
    at: atTime,
    type: "relay_switched",
    actor: "operator",
    device: "relay_card",
    details: {},
  });

const cases: {
  name: string;
  before: Partial<LiveState>;
  message: LiveMessage;
  want: Partial<LiveState>;
}[] = [
  {
    name: "Measurements become the latest values, newest per series, and join the Trend window",
    before: {
      latest: measurements(["temperature", 25, "2026-11-26T11:59:58Z"]),
      problem: new Error("lost"),
    },
    message: {
      type: "measurements",
      measurements: measurements(
        ["temperature", 26, "2026-11-26T11:59:59Z"],
        ["humidity", 50, "2026-11-26T11:59:59Z"],
      ),
    },
    want: {
      latest: measurements(
        ["temperature", 26, "2026-11-26T11:59:59Z"],
        ["humidity", 50, "2026-11-26T11:59:59Z"],
      ),
      recent: measurements(
        ["temperature", 26, "2026-11-26T11:59:59Z"],
        ["humidity", 50, "2026-11-26T11:59:59Z"],
      ),
      problem: undefined,
      updatedAt: now,
    },
  },
  {
    name: "an older value never replaces a newer latest value",
    before: { latest: measurements(["temperature", 26, "2026-11-26T11:59:59Z"]) },
    message: {
      type: "measurements",
      measurements: measurements(["temperature", 25, "2026-11-26T11:59:50Z"]),
    },
    want: {
      latest: measurements(["temperature", 26, "2026-11-26T11:59:59Z"]),
      recent: measurements(["temperature", 25, "2026-11-26T11:59:50Z"]), // still part of the Trend
      updatedAt: now,
    },
  },
  {
    name: "Measurements older than the Trend window drop out of it",
    before: { recent: measurements(["temperature", 20, "2026-11-26T11:49:00Z"]) },
    message: {
      type: "measurements",
      measurements: measurements(["temperature", 26, "2026-11-26T11:59:59Z"]),
    },
    want: {
      latest: measurements(["temperature", 26, "2026-11-26T11:59:59Z"]),
      recent: measurements(["temperature", 26, "2026-11-26T11:59:59Z"]),
      updatedAt: now,
    },
  },
  {
    name: "a Device's new health replaces its old one; other Devices stay",
    before: { devices: [health("sensor", "online"), health("relay_card", "online")] },
    message: { type: "device_status", device: health("sensor", "degraded") },
    want: { devices: [health("sensor", "degraded"), health("relay_card", "online")] },
  },
  {
    name: "a Device not yet known is added",
    before: { devices: undefined },
    message: { type: "device_status", device: health("sensor", "online") },
    want: { devices: [health("sensor", "online")] },
  },
  {
    name: "relay states replace the Channels shown",
    before: { relays: relaysJson.parse([{ channel: 1, label: "Fan 1", on: false }]) },
    message: {
      type: "relay_states",
      channels: relaysJson.parse([{ channel: 1, label: "Fan 1", on: true }]),
    },
    want: { relays: relaysJson.parse([{ channel: 1, label: "Fan 1", on: true }]) },
  },
  {
    name: "an Event joins the log, newest first, each once",
    before: { events: [event(1, "2026-11-26T11:00:00Z")] },
    message: { type: "event", event: event(2, "2026-11-26T11:30:00Z") },
    want: { events: [event(2, "2026-11-26T11:30:00Z"), event(1, "2026-11-26T11:00:00Z")] },
  },
  {
    name: "newer settings of a rule are shown",
    before: { fanControls: [fanControl(2, 30), fanControl(5, 33, "booster")] },
    message: { type: "fan_control", fanControl: fanControl(3, 31) },
    want: { fanControls: [fanControl(3, 31), fanControl(5, 33, "booster")] },
  },
  {
    name: "a push older than the rule's settings shown (e.g. a save's answer came first) is ignored",
    before: { fanControls: [fanControl(3, 31)] },
    message: { type: "fan_control", fanControl: fanControl(2, 30) },
    want: { fanControls: [fanControl(3, 31)] },
  },
  {
    name: "versions count per rule: a rule's first save shows beside another rule's fifth",
    before: { fanControls: [fanControl(5, 33), fanControl(0, 30, "booster")] },
    message: { type: "fan_control", fanControl: fanControl(1, 32, "booster") },
    want: { fanControls: [fanControl(5, 33), fanControl(1, 32, "booster")] },
  },
];

describe("applyMessage", () => {
  it.each(cases)("$name", ({ before, message, want }) => {
    const state = { ...initialState, ...before };
    const next = applyMessage(state, message, at);
    expect(next).toEqual({ ...state, ...want });
  });
});
