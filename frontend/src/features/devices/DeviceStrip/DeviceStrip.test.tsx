import { delay, HttpResponse, type HttpResponseResolver } from "msw";
import { BACK_FILL_DELAY_MS } from "@/test/constants";
import { FRESH } from "@/test/constants";
import { serveLive, type LiveServer } from "@/test/live";
import {
  byTextOrLabel,
  deviceJson,
  expectScreen,
  renderConsole,
  serveInOrder,
  startAt,
  temperature,
} from "@/test/panel";

// Device health on screen: the strip above the faces says each Device's
// status, and a Device that isn't Online makes its values Stale.
type Step = {
  act?: (live: LiveServer) => void;
  shows: string[];
  hides?: string[];
};

type DeviceCase = {
  name: string;
  devices: (object[] | HttpResponseResolver)[]; // /api/devices answers, one per back-fill
  steps: Step[];
};

const SEEN = "2026-11-25T10:42:03Z";
const FAILED = "2026-11-25T10:42:05Z";

const deviceCases: DeviceCase[] = [
  {
    name: "an Online Sensor: plain status and when it was last seen",
    devices: [[deviceJson("online", { lastSeen: SEEN })]],
    steps: [
      {
        shows: ["Sensor", "Online", "Last seen 10:42:03"],
        hides: ["Degraded", "Offline", "Stale"],
      },
    ],
  },
  {
    name: "a Sensor not Polled yet",
    devices: [[deviceJson("unknown")]],
    steps: [{ shows: ["Sensor", "Waiting for the first poll"], hides: ["Last seen", "Online"] }],
  },
  {
    name: "a Degraded Sensor says why, and its fresh values are Stale",
    devices: [
      [deviceJson("degraded", { lastSeen: SEEN, lastError: "timeout", lastErrorAt: FAILED })],
    ],
    steps: [
      {
        shows: [
          "Degraded",
          "Last seen 10:42:03",
          "No answer within the time limit.",
          "Stale",
          "Temperature updates stopped at 10:42:06",
        ],
      },
    ],
  },
  {
    name: "an Offline Sensor that never answered",
    devices: [[deviceJson("offline", { lastError: "connection_failed", lastErrorAt: FAILED })]],
    steps: [
      {
        shows: ["Offline", "Can't connect to the device.", "Stale"],
        hides: ["Last seen"],
      },
    ],
  },
  {
    name: "each error code has its own words",
    devices: [
      [
        deviceJson("offline", { lastError: "malformed_response", lastErrorAt: FAILED }),
        deviceJson("offline", { lastError: "out_of_range", lastErrorAt: FAILED, device: "a" }),
        deviceJson("offline", { lastError: "modbus_exception", lastErrorAt: FAILED, device: "b" }),
        deviceJson("offline", { lastError: "something_new", lastErrorAt: FAILED, device: "c" }),
      ],
    ],
    steps: [
      {
        shows: [
          "The device sent a response this console can't read.",
          "The device reported an impossible value.",
          "The device refused the request.",
          "The device failed for an unrecognised reason.",
        ],
        hides: ["something_new"],
      },
    ],
  },
  {
    name: "values from a Device the backend reports no health for are Stale",
    devices: [[]],
    steps: [{ shows: ["26.0", "Stale"], hides: ["Online"] }],
  },
  {
    name: "an Online Sensor keeps its last error to itself",
    devices: [
      [deviceJson("online", { lastSeen: SEEN, lastError: "timeout", lastErrorAt: FAILED })],
    ],
    steps: [{ shows: ["Online"], hides: ["No answer within the time limit.", "Stale"] }],
  },
  {
    name: "a pushed status change updates strip and faces; recovery clears both",
    devices: [[deviceJson("online", { lastSeen: FRESH })]],
    steps: [
      { shows: ["Online", "26.0"], hides: ["Stale"] },
      {
        act: (live) => {
          live.pushDeviceStatus(
            deviceJson("offline", { lastSeen: FRESH, lastError: "timeout", lastErrorAt: FAILED }),
          );
        },
        shows: ["Offline", "No answer within the time limit.", "Stale"],
        hides: ["Online"],
      },
      {
        act: (live) => {
          live.pushDeviceStatus(
            deviceJson("online", { lastSeen: FRESH, lastError: "timeout", lastErrorAt: FAILED }),
          );
        },
        shows: ["Online"],
        hides: ["Offline", "Stale", "No answer"],
      },
    ],
  },
  {
    name: "every reconnect back-fills the strip",
    devices: [
      [deviceJson("online", { lastSeen: FRESH })],
      [deviceJson("offline", { lastSeen: FRESH, lastError: "timeout", lastErrorAt: FAILED })],
    ],
    steps: [
      { shows: ["Online"] },
      {
        act: (live) => {
          live.dropAll();
        },
        shows: ["Offline", "Stale"],
        hides: ["Online"],
      },
    ],
  },
  {
    name: "a status pushed during a reconnect is never replaced by an older back-fill",
    devices: [
      [deviceJson("online", { lastSeen: FRESH })],
      async () => {
        await delay(BACK_FILL_DELAY_MS); // the push below arrives first
        return HttpResponse.json([deviceJson("online", { lastSeen: "2026-11-25T10:42:07Z" })]);
      },
    ],
    steps: [
      { shows: ["Online"] },
      {
        act: (live) => {
          live.pushStatusOnConnect(
            deviceJson("offline", {
              lastSeen: "2026-11-25T10:42:07Z",
              lastError: "timeout",
              lastErrorAt: "2026-11-25T10:42:10Z",
            }),
          );
          live.dropAll();
        },
        shows: ["Offline", "No answer within the time limit."],
        hides: ["Online"],
      },
    ],
  },
];

describe("Device strip", () => {
  it.each(deviceCases)("$name", async ({ devices, steps }) => {
    startAt();
    serveInOrder([() => HttpResponse.json([temperature(26, FRESH)])], [], devices);
    const live = serveLive();

    renderConsole();

    for (const { act, shows, hides = [] } of steps) {
      act?.(live);
      await expectScreen(byTextOrLabel, shows, hides);
    }
  });
});
