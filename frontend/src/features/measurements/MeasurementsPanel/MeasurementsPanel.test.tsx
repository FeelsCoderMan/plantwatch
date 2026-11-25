import { delay, HttpResponse, type HttpResponseResolver } from "msw";
import { FRESH, OLD } from "@/test/constants";
import {
  byText,
  expectScreen,
  humidity,
  renderPanel,
  serveInOrder,
  startAt,
  temperature,
} from "@/test/panel";

type Case = {
  name: string;
  responses: HttpResponseResolver[]; // served in order; the last one repeats
  shows: string[];
  hides?: string[];
  transient?: boolean; // a passing state: don't require it to hold steady
};

const cases: Case[] = [
  {
    name: "loading before the first answer",
    responses: [() => delay("infinite")],
    shows: ["Loading measurements"],
    transient: true,
  },
  {
    name: "each Quantity's value with its unit and measurement time",
    responses: [() => HttpResponse.json([temperature(26.5, FRESH), humidity(54, FRESH)])],
    shows: ["Temperature", "26.5", "°C", "Humidity", "54.0", "%", "Measured 10:42:06"],
    hides: ["Loading measurements", "Stale"],
  },
  {
    name: "a Measurement older than the stale threshold is marked Stale",
    responses: [() => HttpResponse.json([temperature(24.1, OLD), humidity(51.3, FRESH)])],
    shows: ["24.1", "Stale", "Measured 10:41:50", "51.3"],
  },
  {
    name: "backend lost after answering: banner, last values kept and marked Stale",
    responses: [
      () => HttpResponse.json([temperature(26.5, FRESH), humidity(54, FRESH)]),
      () => HttpResponse.error(),
    ],
    shows: ["Can't reach the backend. Showing values from 10:42:06.", "26.5", "54.0", "Stale"],
  },
  {
    name: "backend never reachable: banner only",
    responses: [() => HttpResponse.error()],
    shows: ["Can't reach the backend."],
    hides: ["Showing values from", "Loading measurements"],
  },
  {
    name: "backend not answering within the time limit is unreachable",
    responses: [() => delay("infinite")],
    shows: ["Can't reach the backend."],
    hides: ["Loading measurements"],
  },
  {
    name: "a 400 is explained by its error code, never by response text",
    responses: [
      () =>
        HttpResponse.json(
          { error_code: "window_too_long", detail: "raw server text" },
          { status: 400 },
        ),
    ],
    shows: ["The requested time window is longer than one hour."],
    hides: ["raw server text", "window_too_long"],
  },
  {
    name: "a gateway error from the proxy means the backend is unreachable",
    responses: [() => new HttpResponse(null, { status: 502 })],
    shows: ["Can't reach the backend."],
    hides: ["answered with an error"],
  },
  {
    name: "nothing measured yet",
    responses: [() => HttpResponse.json([])],
    shows: ["Waiting for the first measurement from the sensor."],
    hides: ["Loading measurements", "Can't reach the backend"],
  },
  {
    name: "malformed answer is reported, never rendered",
    responses: [() => HttpResponse.json([{ quantity: "temperature", value: "hot" }])],
    shows: ["The backend sent measurements in a format this console can't read."],
    hides: ["NaN", "hot", "Can't reach the backend"],
  },
  {
    name: "backend answering with a server error is not called unreachable",
    responses: [() => new HttpResponse(null, { status: 500 })],
    shows: ["The backend answered with an error (500)."],
    hides: ["Can't reach the backend"],
  },
];

describe("MeasurementsPanel", () => {
  it.each(cases)("$name", async ({ responses, shows, hides = [], transient = false }) => {
    startAt();
    serveInOrder(responses);

    renderPanel();

    await expectScreen(byText, shows, hides, transient);
  });
});
