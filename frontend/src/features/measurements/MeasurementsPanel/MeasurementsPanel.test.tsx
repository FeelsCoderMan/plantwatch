import { fireEvent, screen } from "@testing-library/react";
import { delay, HttpResponse, type HttpResponseResolver } from "msw";
import { MS_PER_MINUTE } from "@/lib/constants";
import { FRESH, NOW, OLD } from "@/test/constants";
import { serveLive } from "@/test/live";
import {
  byText,
  expectScreen,
  humidity,
  renderConsole,
  serveInOrder,
  startAt,
  temperature,
} from "@/test/panel";

type Case = {
  name: string;
  responses: HttpResponseResolver[]; // the latest values' back-fill answers, in order; the last repeats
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
    name: "backend never reachable: banner only",
    responses: [() => HttpResponse.error()],
    shows: ["Can't connect to the server."],
    hides: ["Showing values from", "Loading measurements"],
  },
  {
    name: "backend not answering within the time limit is unreachable",
    responses: [() => delay("infinite")],
    shows: ["Can't connect to the server."],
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
    shows: ["Can't connect to the server."],
    hides: ["ran into a problem"],
  },
  {
    name: "nothing measured yet",
    responses: [() => HttpResponse.json([])],
    shows: ["Waiting for the first measurement from the sensor."],
    hides: ["Loading measurements", "Can't connect to the server"],
  },
  {
    name: "malformed answer is reported, never rendered",
    responses: [() => HttpResponse.json([{ quantity: "temperature", value: "hot" }])],
    shows: ["Received data the console can't display."],
    hides: ["NaN", "hot", "Can't connect to the server"],
  },
  {
    name: "backend answering with a server error is not called unreachable",
    responses: [() => new HttpResponse(null, { status: 500 })],
    shows: ["The server ran into a problem. Try again shortly."],
    hides: ["Can't connect to the server"],
  },
];

describe("MeasurementsPanel", () => {
  it.each(cases)("$name", async ({ responses, shows, hides = [], transient = false }) => {
    startAt();
    serveInOrder(responses);
    serveLive();

    renderConsole();

    await expectScreen(byText, shows, hides, transient);
  });
});

describe("Time range", () => {
  it("a selection the 10-minute window has slid past ends: the console is live again", async () => {
    startAt();
    serveInOrder([() => HttpResponse.json([temperature(26, FRESH)])]);
    serveLive();
    renderConsole();

    const strip = await screen.findByRole("group", { name: /Time range/ });
    fireEvent.keyDown(strip, { key: "ArrowLeft" }); // selects the last minute
    await expectScreen(byText, ["Paused: 10:41:07 to 10:42:07"], []);

    vi.setSystemTime(new Date(NOW.getTime() + 11 * MS_PER_MINUTE));

    await expectScreen(byText, ["Live: the last 10 minutes"], ["Paused", "Back to live"]);
  });
});
