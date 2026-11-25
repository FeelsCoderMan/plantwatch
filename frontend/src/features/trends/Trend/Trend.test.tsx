import { HttpResponse, type HttpResponseResolver } from "msw";
import { FRESH } from "@/test/constants";
import {
  byTextOrLabel,
  expectScreen,
  renderPanel,
  serveInOrder,
  startAt,
  temperature,
} from "@/test/panel";

// The Trend is drawn on a canvas; tests read what it shows through its text
// alternative (caption) and its Caution mark's accessible label. It is rendered
// through the panel, which is where its data comes from.
type TrendCase = {
  name: string;
  history: object[] | HttpResponseResolver;
  responses: HttpResponseResolver[];
  shows: string[]; // caption text or Caution mark labels
  hides?: string[];
};

const trendCases: TrendCase[] = [
  {
    name: "back-fills from history",
    history: [
      temperature(21, "2026-11-25T10:40:00Z"),
      temperature(21.5, "2026-11-25T10:40:01Z"),
      temperature(22, "2026-11-25T10:40:02Z"),
    ],
    responses: [() => HttpResponse.json([temperature(22, "2026-11-25T10:40:02Z")])],
    shows: [
      "Temperature, last 10 minutes: 3 measurements from 10:40:00 to 10:40:02, ranging 21.0 to 22.0 °C.",
    ],
  },
  {
    name: "appends each new polled value",
    history: [temperature(25, "2026-11-25T10:42:04Z"), temperature(25.5, "2026-11-25T10:42:05Z")],
    responses: [() => HttpResponse.json([temperature(26, FRESH)])],
    shows: [
      "Temperature, last 10 minutes: 3 measurements from 10:42:04 to 10:42:06, ranging 25.0 to 26.0 °C.",
    ],
  },
  {
    name: "a gap longer than the stale threshold breaks the line",
    history: [
      temperature(20, "2026-11-25T10:40:00Z"),
      temperature(20.1, "2026-11-25T10:40:01Z"),
      temperature(20.2, "2026-11-25T10:41:00Z"),
      temperature(20.3, "2026-11-25T10:41:01Z"),
    ],
    responses: [() => HttpResponse.json([temperature(20.3, "2026-11-25T10:41:01Z")])],
    shows: ["Gap from 10:40:01 to 10:41:00."],
  },
  {
    name: "updates stopping shows the Caution mark",
    history: [temperature(26, FRESH)],
    responses: [() => HttpResponse.json([temperature(26, FRESH)]), () => HttpResponse.error()],
    shows: ["Temperature updates stopped at 10:42:06"],
  },
  {
    name: "no Caution mark while updates arrive",
    history: [temperature(26, FRESH)],
    responses: [() => HttpResponse.json([temperature(26, FRESH)])],
    shows: ["Temperature, last 10 minutes: 1 measurement"],
    hides: ["updates stopped"],
  },
  {
    name: "history that fails to load is reported on the Trend",
    history: () => new HttpResponse(null, { status: 500 }),
    responses: [() => HttpResponse.json([temperature(26, FRESH)])],
    shows: ["Couldn't load the last 10 minutes. The backend answered with an error (500)."],
  },
  {
    name: "two Devices reporting the same Quantity keep separate Trends",
    history: [
      temperature(25, "2026-11-25T10:42:05Z"),
      temperature(299, "2026-11-25T10:42:05Z", "thermocouple"),
    ],
    responses: [
      () => HttpResponse.json([temperature(26, FRESH), temperature(300, FRESH, "thermocouple")]),
    ],
    shows: [
      "Temperature, last 10 minutes: 2 measurements from 10:42:05 to 10:42:06, ranging 25.0 to 26.0 °C.",
      "Temperature, last 10 minutes: 2 measurements from 10:42:05 to 10:42:06, ranging 299.0 to 300.0 °C.",
    ],
  },
];

describe("Trend", () => {
  it.each(trendCases)("$name", async ({ history, responses, shows, hides = [] }) => {
    startAt();
    serveInOrder(responses, history);

    renderPanel();

    await expectScreen(byTextOrLabel, shows, hides);
  });
});
