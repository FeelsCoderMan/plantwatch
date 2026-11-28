import { describe, expect, it } from "vitest";
import {
  auditEventJson,
  fanAutoSwitchedDetailsJson,
  fanControlChangedDetailsJson,
} from "@/api/schema";
import { describeEvent } from "@/features/events/describe";

// One describer per Event type: its sentence, and whether it reports a
// problem. A type this console doesn't know, or details that don't match
// their type, is said as unrecognised, never shown raw.
const event = (type: string, actor: string, device: string, details: unknown) =>
  auditEventJson.parse({ id: 1, at: "2026-11-25T10:42:00Z", type, actor, device, details });

describe("describeEvent", () => {
  it.each([
    {
      name: "a person switched a Channel",
      e: event("relay_switched", "operator", "relay_card", {
        channel: 1,
        label: "Fan 1",
        on: true,
      }),
      want: { sentence: "operator turned Fan 1 on", problem: false },
    },
    {
      name: "a switch that failed, with why",
      e: event("relay_switch_failed", "operator", "relay_card", {
        channel: 2,
        label: "Heater",
        wanted: false,
        error_code: "relay_unreachable",
      }),
      want: {
        sentence: "operator tried to turn Heater off: the relay card didn't answer.",
        problem: true,
      },
    },
    {
      name: "a Device going down, with why",
      e: event("device_status_changed", "system", "sensor", {
        from: "degraded",
        to: "offline",
        last_error: "timeout",
      }),
      want: { sentence: "Sensor went Offline: No answer within the time limit.", problem: true },
    },
    {
      name: "a Device coming back",
      e: event("device_status_changed", "system", "relay_card", {
        from: "offline",
        to: "online",
        last_error: "timeout",
      }),
      want: { sentence: "Relay card went Online", problem: false },
    },
    {
      name: "Fan control switching the fan",
      e: event("fan_auto_switched", "system", "relay_card", {
        channel: 1,
        label: "Fan 1",
        on: true,
        temperature: 30.4,
        threshold: 30,
      }),
      want: { sentence: "System turned Fan 1 on: 30.4 °C rose above 30.0 °C", problem: false },
    },
    {
      name: "someone changing Fan control's Mode and Band",
      e: event("fan_control_changed", "operator", "relay_card", {
        rule: "fan-1",
        from: { mode: "manual", lower: 26, upper: 29 },
        to: { mode: "auto", lower: 25, upper: 28.5 },
      }),
      want: {
        sentence:
          "operator changed Fan control: Mode Manual → Auto, Band 26.0–29.0 °C → 25.0–28.5 °C",
        problem: false,
      },
    },
    {
      name: "an Event type this console doesn't know",
      e: event("thresholds_changed", "operator", "relay_card", {}),
      want: { sentence: "Something happened (unrecognised event).", problem: false },
    },
    {
      name: "details that don't match their type",
      e: event("relay_switched", "operator", "relay_card", { channel: "one" }),
      want: { sentence: "Something happened (unrecognised event).", problem: false },
    },
  ])("$name", ({ e, want }) => {
    expect(describeEvent(e)).toEqual(want);
  });
});

// Fan control's Events name their rule (older ones, recorded before rules had
// ids, don't), so the details keep it when it is there.
describe("Fan control Event details", () => {
  const switched = { channel: 1, label: "Fan 1", on: true, temperature: 30.5, threshold: 30 };
  const settings = { mode: "auto", lower: 27, upper: 30 };
  it.each([
    {
      name: "a switch names its rule",
      parse: () => fanAutoSwitchedDetailsJson.parse({ ...switched, rule: "booster" }).rule,
      want: "booster",
    },
    {
      name: "an older switch has none",
      parse: () => fanAutoSwitchedDetailsJson.parse(switched).rule,
      want: undefined,
    },
    {
      name: "a change names its rule",
      parse: () =>
        fanControlChangedDetailsJson.parse({ rule: "booster", from: settings, to: settings }).rule,
      want: "booster",
    },
  ])("$name", ({ parse, want }) => {
    expect(parse()).toEqual(want);
  });
});
