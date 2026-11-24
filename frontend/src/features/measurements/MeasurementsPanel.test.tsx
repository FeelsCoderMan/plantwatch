import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { delay, http, HttpResponse, type HttpResponseResolver } from "msw";
import { server } from "../../test/server";
import { MeasurementsPanel } from "./MeasurementsPanel";

const NOW = new Date("2026-11-25T10:42:07Z"); // the wall clock during each test
const REFRESH_MS = 50; // fast polling keeps tests quick
const STALE_AFTER_MS = 3_000; // same rule as production: 3 s
const REQUEST_TIMEOUT_MS = 100; // short, so the never-answering case resolves quickly
const SETTLE_MS = 5 * REFRESH_MS + REQUEST_TIMEOUT_MS; // several more refresh cycles
const SAMPLE_EVERY_MS = 10; // how often the steady-screen check looks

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

const FRESH = "2026-11-25T10:42:06Z"; // 1 s before NOW
const OLD = "2026-11-25T10:41:50Z"; // 17 s before NOW: past the 3 s threshold

function temperature(value: number, measuredAt: string) {
  return { device: "sensor", quantity: "temperature", value, unit: "°C", measured_at: measuredAt };
}

function humidity(value: number, measuredAt: string) {
  return { device: "sensor", quantity: "humidity", value, unit: "%", measured_at: measuredAt };
}

describe("MeasurementsPanel", () => {
  it.each(cases)("$name", async ({ responses, shows, hides = [], transient = false }) => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(NOW);
    serveInOrder(responses);

    renderPanel();

    for (const text of shows) {
      expect((await screen.findAllByText(text, { exact: false })).length).toBeGreaterThan(0);
    }
    assertScreen(shows, hides);

    if (transient) {
      return;
    }
    // The screen must hold steady through several more refresh cycles, never
    // flickering back (e.g. to "Loading") between attempts.
    for (let elapsed = 0; elapsed < SETTLE_MS; elapsed += SAMPLE_EVERY_MS) {
      await new Promise((resolve) => setTimeout(resolve, SAMPLE_EVERY_MS));
      assertScreen(shows, hides);
    }
  });
});

function assertScreen(shows: string[], hides: string[]) {
  for (const text of shows) {
    expect(screen.queryAllByText(text, { exact: false }).length).toBeGreaterThan(0);
  }
  for (const text of hides) {
    expect(screen.queryByText(text, { exact: false })).not.toBeInTheDocument();
  }
}

function renderPanel() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <MeasurementsPanel
        refreshIntervalMs={REFRESH_MS}
        requestTimeoutMs={REQUEST_TIMEOUT_MS}
        staleAfterMs={STALE_AFTER_MS}
      />
    </QueryClientProvider>,
  );
}

// serveInOrder answers successive requests with responses in order, then keeps
// repeating the last one.
function serveInOrder(responses: HttpResponseResolver[]) {
  let call = 0;
  server.use(
    http.get("/api/measurements/latest", (info) => {
      const resolver = nthOrLast(responses, call);
      call++;
      return resolver ? resolver(info) : HttpResponse.error();
    }),
  );
}

// nthOrLast returns items[n], or the last item once n runs past the end.
function nthOrLast<T>(items: T[], n: number): T | undefined {
  return items[Math.min(n, items.length - 1)];
}
