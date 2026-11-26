import { fireEvent, screen } from "@testing-library/react";
import { HttpResponse, http } from "msw";
import { FRESH, OPERATOR_PERMS } from "@/test/constants";
import { serveLive, type LiveServer } from "@/test/live";
import {
  byTextOrLabel,
  expectScreen,
  renderApp,
  serveInOrder,
  serveSession,
  sessionAs,
  startAt,
  temperature,
} from "@/test/panel";
import { server } from "@/test/server";

// The Events section: newest first, each Event in words.
function event(
  id: number,
  at: string,
  type: string,
  actor: string,
  device: string,
  details: object,
) {
  return { id, at, type, actor, device, details };
}

const switched = event(3, "2026-11-25T10:42:07Z", "relay_switched", "operator", "relay_card", {
  channel: 1,
  label: "Fan 1",
  on: true,
});
const failed = event(2, "2026-11-25T10:42:05Z", "relay_switch_failed", "operator", "relay_card", {
  channel: 2,
  label: "Heater",
  wanted: false,
  error_code: "relay_unreachable",
});
const wentOffline = event(1, "2026-11-25T10:42:01Z", "device_status_changed", "system", "sensor", {
  from: "degraded",
  to: "offline",
  last_error: "timeout",
});
const cameBack = event(4, "2026-11-25T10:42:09Z", "device_status_changed", "system", "relay_card", {
  from: "offline",
  to: "online",
  last_error: "connection_failed",
});
const unknownType = event(5, "2026-11-25T10:42:10Z", "thresholds_changed", "operator", "", {
  upper: 30,
});

type EventCase = {
  name: string;
  backFill: object[];
  steps: { act?: (live: LiveServer) => void; shows: string[]; hides?: string[] }[];
};

const eventCases: EventCase[] = [
  {
    name: "each Event in words, with its date and time",
    backFill: [switched, failed, wentOffline],
    steps: [
      {
        shows: [
          "2026-11-25 10:42:07",
          "operator turned Fan 1 on",
          "operator tried to turn Heater off: the relay card didn't answer.",
          "Sensor went Offline: No answer within the time limit.",
        ],
        hides: ["relay_unreachable", "relay_switched", "timeout"],
      },
    ],
  },
  {
    name: "Fan control's switches say what triggered them",
    backFill: [
      event(7, "2026-11-25T10:42:08Z", "fan_auto_switched", "system", "relay_card", {
        channel: 1,
        label: "Fan 1",
        on: true,
        temperature: 30.4,
        threshold: 30,
      }),
      event(6, "2026-11-25T10:42:02Z", "fan_auto_switched", "system", "relay_card", {
        channel: 1,
        label: "Fan 1",
        on: false,
        temperature: 26.9,
        threshold: 27,
      }),
    ],
    steps: [
      {
        shows: [
          "System turned Fan 1 on: 30.4 °C rose above 30.0 °C",
          "System turned Fan 1 off: 26.9 °C fell below 27.0 °C",
        ],
        hides: ["fan_auto_switched"],
      },
    ],
  },
  {
    name: "a Fan control change says who changed what, from and to",
    backFill: [
      event(10, "2026-11-25T10:42:09Z", "fan_control_changed", "operator", "relay_card", {
        rule: "fan-1",
        from: { mode: "auto", lower: 27, upper: 30 },
        to: { mode: "auto", lower: 26, upper: 29 },
      }),
      event(9, "2026-11-25T10:42:08Z", "fan_control_changed", "operator2", "relay_card", {
        rule: "fan-1",
        from: { mode: "auto", lower: 27, upper: 30 },
        to: { mode: "manual", lower: 27, upper: 30 },
      }),
      event(8, "2026-11-25T10:42:07Z", "fan_control_changed", "operator", "relay_card", {
        rule: "fan-1",
        from: { mode: "manual", lower: 26, upper: 29 },
        to: { mode: "auto", lower: 25, upper: 28.5 },
      }),
    ],
    steps: [
      {
        shows: [
          "operator changed Fan control: Band 27.0–30.0 °C → 26.0–29.0 °C",
          "operator2 changed Fan control: Mode Auto → Manual",
          "operator changed Fan control: Mode Manual → Auto, Band 26.0–29.0 °C → 25.0–28.5 °C",
        ],
      },
    ],
  },
  {
    name: "a manual switch refused in Auto says why",
    backFill: [
      event(11, "2026-11-25T10:42:07Z", "relay_switch_failed", "operator", "relay_card", {
        channel: 1,
        label: "Fan 1",
        wanted: true,
        error_code: "auto_control_active",
      }),
    ],
    steps: [
      {
        shows: ["operator tried to turn Fan 1 on: Fan control drives it in Auto."],
        hides: ["auto_control_active"],
      },
    ],
  },
  {
    name: "a Device coming back is said plainly",
    backFill: [cameBack],
    steps: [{ shows: ["Relay card went Online"], hides: ["Can't connect to the device."] }],
  },
  {
    name: "the platform's own actions name it System",
    backFill: [
      event(6, "2026-11-25T10:42:11Z", "relay_switched", "system", "relay_card", {
        channel: 1,
        label: "Fan 1",
        on: false,
      }),
    ],
    steps: [{ shows: ["System turned Fan 1 off"], hides: ["system turned"] }],
  },
  {
    name: "an Event type this console doesn't know yet",
    backFill: [unknownType],
    steps: [{ shows: ["Something happened (unrecognised event)."], hides: ["thresholds_changed"] }],
  },
  {
    name: "a pushed Event joins the list",
    backFill: [failed],
    steps: [
      { shows: ["operator tried to turn Heater off"] },
      {
        act: (live) => {
          live.pushEvent(switched);
        },
        shows: ["operator turned Fan 1 on", "operator tried to turn Heater off"],
      },
    ],
  },
];

describe("Events", () => {
  it.each(eventCases)("$name", async ({ backFill, steps }) => {
    startAt();
    serveInOrder([() => HttpResponse.json([temperature(26, FRESH)])]);
    serveSession([sessionAs("operator", OPERATOR_PERMS)]);
    server.use(http.get("/api/events", () => HttpResponse.json(backFill)));
    const live = serveLive();

    renderApp();
    fireEvent.click(await screen.findByRole("tab", { name: "Events" }));

    for (const { act, shows, hides = [] } of steps) {
      act?.(live);
      await expectScreen(byTextOrLabel, shows, hides); // case-sensitive: "System" vs "system"
    }
  });
});
