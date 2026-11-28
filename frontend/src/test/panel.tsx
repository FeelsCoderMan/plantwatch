import { CAPABILITIES } from "@/api/constants";
import { render, screen } from "@testing-library/react";
import { http, HttpResponse, type HttpResponseResolver } from "msw";
import { Console } from "@/app/Console/Console";
import { ThemeProvider } from "@/components/ThemeProvider/ThemeProvider";
import { ThemeSwitch } from "@/features/theme/ThemeSwitch/ThemeSwitch";
import { SessionGate } from "@/app/SessionGate/SessionGate";
import { StatusLine } from "@/app/StatusLine/StatusLine";
import { DeviceStrip } from "@/features/devices/DeviceStrip/DeviceStrip";
import { LiveProvider } from "@/live/LiveProvider/LiveProvider";
import { liveOptions } from "@/live/liveFeed";
import { MeasurementsPanel } from "@/features/measurements/MeasurementsPanel/MeasurementsPanel";
import {
  FRESH,
  NOW,
  POLL_SUCCESS_REFRESH_MS,
  RELAY_LABELS,
  SESSION_EXPIRES,
  RECONNECT_INITIAL_MS,
  RECONNECT_MAX_MS,
  REFRESH_MS,
  REQUEST_TIMEOUT_MS,
  SAMPLE_EVERY_MS,
  SETTLE_MS,
  STALE_AFTER_MS,
} from "@/test/constants";
import { server } from "@/test/server";

// Shared scaffolding for tests that render the measurements panel against a
// backend faked with MSW.

// A Measurement as the backend sends it.
export function measurementJson(
  quantity: string,
  unit: string,
  value: number,
  measuredAt: string,
  device = "sensor",
) {
  return { device, quantity, value, unit, measured_at: measuredAt };
}

export function temperature(value: number, measuredAt: string, device = "sensor") {
  return measurementJson("temperature", "°C", value, measuredAt, device);
}

export function humidity(value: number, measuredAt: string, device = "sensor") {
  return measurementJson("humidity", "%", value, measuredAt, device);
}

// A Device's health as the backend sends it; unknowns are null.
export function deviceJson(
  status: string,
  { lastSeen = null, lastError = null, lastErrorAt = null, device = "sensor" }: DeviceFields = {},
) {
  return {
    device,
    status,
    last_seen: lastSeen,
    last_error: lastError,
    last_error_at: lastErrorAt,
  };
}

type DeviceFields = {
  lastSeen?: string | null;
  lastError?: string | null;
  lastErrorAt?: string | null;
  device?: string;
};

// ONLINE_SENSOR is what /api/devices answers unless a test says otherwise.
const ONLINE_SENSOR = [deviceJson("online", { lastSeen: FRESH })];

// startAt fixes the wall clock at NOW (timers keep running normally).
export function startAt() {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(NOW);
}

// serveInOrder answers successive /latest requests (one per back-fill) with
// responses in order, then keeps repeating the last one. History answers with `history`: a list
// of Measurements (empty by default) or a resolver, e.g. a failure.
// /api/devices answers with `devices`, one per back-fill in order (the last
// repeats): a list, or a resolver (e.g. a slow answer). By default the
// Sensor is Online.
export function serveInOrder(
  responses: HttpResponseResolver[],
  history: object[] | HttpResponseResolver = [],
  devices: (object[] | HttpResponseResolver)[] = [ONLINE_SENSOR],
) {
  let devicesCall = 0;
  let call = 0;
  server.use(
    http.get("/api/measurements/latest", (info) => {
      const resolver = nthOrLast(responses, call);
      call++;
      return resolver ? resolver(info) : HttpResponse.error();
    }),
    http.get("/api/measurements", (info) =>
      typeof history === "function" ? history(info) : HttpResponse.json(history),
    ),
    http.get("/api/devices", (info) => {
      const answer = nthOrLast(devices, devicesCall) ?? [];
      devicesCall++;
      return typeof answer === "function" ? answer(info) : HttpResponse.json(answer);
    }),
    http.get("/api/relays", () =>
      HttpResponse.json(channels([false, false, false, false, false, false, false, false])),
    ),
    http.get("/api/events", () => HttpResponse.json([])),
    http.get("/api/fan-control", () => HttpResponse.json([fanControl()])),
    http.get("/api/metrics/poll-success", () =>
      HttpResponse.json([{ device: "sensor", ratio: null }]),
    ),
  );
}

// fanControl is one rule of GET /api/fan-control: fan-1 driving Fan 1, the
// defaults (Auto, on above 30 °C, off below 27 °C, never saved) unless changed.
export function fanControl(changes: object = {}) {
  return {
    rule: "fan-1",
    channels: [{ channel: 1, label: "Fan 1" }],
    mode: "auto",
    lower: 27,
    upper: 30,
    version: 0,
    updated_by: null,
    updated_at: null,
    ...changes,
  };
}

// channels is GET /api/relays for the given states (null = unknown).
export function channels(states: (boolean | null)[]) {
  return states.map((on, i) => ({ channel: i + 1, label: RELAY_LABELS[i] ?? "", on }));
}

// serveSession fakes the session endpoints: /me answers in order (the last
// repeats), login answers with `login`, logout always succeeds.
export function serveSession(
  me: HttpResponseResolver[],
  login: HttpResponseResolver = me[0] ?? signedOut,
  refresh: HttpResponseResolver[] = [signedOut],
): () => number {
  let call = 0;
  let refreshes = 0;
  server.use(
    http.get("/api/auth/me", (info) => {
      const answer = nthOrLast(me, call) ?? signedOut;
      call++;
      return answer(info);
    }),
    http.post("/api/auth/login", login),
    http.post("/api/auth/logout", () => new HttpResponse(null, { status: 204 })),
    http.post("/api/auth/refresh", (info) => {
      const answer = nthOrLast(refresh, refreshes) ?? signedOut;
      refreshes++;
      return answer(info);
    }),
  );
  return () => refreshes;
}

// sessionAs answers /me (or login, or refresh) as username holding perms,
// until expiresAt (by default, far after the test ends).
export function sessionAs(
  username: string,
  perms: string[],
  expiresAt: string = SESSION_EXPIRES,
): HttpResponseResolver {
  return () => HttpResponse.json({ username, perms, expires_at: expiresAt });
}

const signedOut: HttpResponseResolver = () => new HttpResponse(null, { status: 401 });

const options = liveOptions(REQUEST_TIMEOUT_MS, {
  initialMs: RECONNECT_INITIAL_MS,
  maxMs: RECONNECT_MAX_MS,
});

// renderConsole renders the status line and the panel on one live connection,
// with test timings. The backend must be faked first (serveInOrder, serveLive).
export function renderConsole() {
  render(
    <LiveProvider options={options} capabilities={CAPABILITIES}>
      <StatusLine />
      <DeviceStrip
        requestTimeoutMs={REQUEST_TIMEOUT_MS}
        pollSuccessRefreshMs={POLL_SUCCESS_REFRESH_MS}
      />
      <MeasurementsPanel refreshIntervalMs={REFRESH_MS} staleAfterMs={STALE_AFTER_MS} />
    </LiveProvider>,
  );
}

// renderApp renders the whole console behind the sign-in gate, with test
// timings. Fake the session endpoints and the backend first.
export function renderApp() {
  render(
    <ThemeProvider>
      <ThemeSwitch />
      <SessionGate requestTimeoutMs={REQUEST_TIMEOUT_MS} renewBackoff={options.backoff}>
        {(controls) => (
          <Console
            controls={controls}
            live={options}
            refreshIntervalMs={REFRESH_MS}
            pollSuccessRefreshMs={POLL_SUCCESS_REFRESH_MS}
            staleAfterMs={STALE_AFTER_MS}
          />
        )}
      </SessionGate>
    </ThemeProvider>,
  );
}

// Finder looks for one piece of text on screen.
export type Finder = {
  find: (text: string) => Promise<HTMLElement[]>;
  query: (text: string) => HTMLElement[];
};

// byText finds text anywhere, even split across child elements.
export const byText: Finder = {
  find: (text) => screen.findAllByText(text, { exact: false }),
  query: (text) => screen.queryAllByText(text, { exact: false }),
};

// byTextOrLabel finds an element's own text or its accessible label (for the
// Trend's caption and its Caution mark).
export const byTextOrLabel: Finder = {
  find: (text) => screen.findAllByText((_, el) => matchesTextOrLabel(el, text)).catch(() => []),
  query: (text) => screen.queryAllByText((_, el) => matchesTextOrLabel(el, text)),
};

// expectScreen waits for every `shows` text, then requires the screen to hold
// steady (all shown, none hidden) through several refresh cycles, unless the
// state is transient.
export async function expectScreen(
  finder: Finder,
  shows: string[],
  hides: string[],
  transient = false,
) {
  for (const text of shows) {
    expect((await finder.find(text)).length).toBeGreaterThan(0);
  }
  if (transient) {
    // Finding each text proved the state; a passing state may already be
    // over by the time the shows could be checked again.
    assertHidden(finder, hides);
    return;
  }
  assertNow(finder, shows, hides);
  for (let elapsed = 0; elapsed < SETTLE_MS; elapsed += SAMPLE_EVERY_MS) {
    await new Promise((resolve) => setTimeout(resolve, SAMPLE_EVERY_MS));
    assertNow(finder, shows, hides);
  }
}

function assertNow(finder: Finder, shows: string[], hides: string[]) {
  for (const text of shows) {
    expect(finder.query(text).length).toBeGreaterThan(0);
  }
  assertHidden(finder, hides);
}

function assertHidden(finder: Finder, hides: string[]) {
  for (const text of hides) {
    expect(finder.query(text)).toHaveLength(0);
  }
}

function matchesTextOrLabel(el: Element | null, text: string): boolean {
  const own = el?.getAttribute("aria-label") ?? "";
  const textOnlyHere = isLeaf(el) ? el.textContent : "";
  return own.includes(text) || textOnlyHere.includes(text);
}

// isLeaf reports whether el is an element with no child elements.
function isLeaf(el: Element | null): el is Element {
  return el !== null && el.childElementCount === 0;
}

// nthOrLast returns items[n], or the last item once n runs past the end.
export function nthOrLast<T>(items: T[], n: number): T | undefined {
  return items[Math.min(n, items.length - 1)];
}
