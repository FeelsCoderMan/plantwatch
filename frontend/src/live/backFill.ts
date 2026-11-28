import { asError, isSessionRefused } from "@/api/errors";
import { fetchDevices } from "@/api/devices";
import { fetchFanControls } from "@/api/fanControl";
import { fetchLatestMeasurements, fetchMeasurementHistory } from "@/api/measurements";
import { fetchRelays } from "@/api/relays";
import type { Capability, Channel, DeviceHealth, FanControl, Measurement } from "@/api/schema";
import { BACK_FILL_NEEDS, HISTORY_TIMEOUT_FACTOR } from "@/live/constants";
import { withBackFill } from "@/live/devices";
import {
  withCurrent,
  withFanControls,
  withHistory,
  type LiveState,
  type Moment,
} from "@/live/state";

// Asked is one back-fill request's outcome, or notAsked when the session may
// not read what it serves (so it was never sent, and changes nothing).
type Asked<T> = PromiseSettledResult<T> | { status: "notAsked" };

// BackFill is what one back-fill fetched: each request's outcome, kept apart
// so one failing request never hides what the others brought.
export type BackFill = {
  devices: Asked<DeviceHealth[]>;
  latest: Asked<Measurement[]>;
  history: Asked<Measurement[]>;
  relays: Asked<Channel[]>;
  fanControls: Asked<FanControl[]>;
};

// fetchBackFill asks, all at once, for everything a reconnect may have missed
// that capabilities may read: Device health, the latest values, the Trend
// window, the relays and Fan control.
export async function fetchBackFill(
  at: Moment,
  timeoutMs: number,
  signal: AbortSignal,
  capabilities: readonly Capability[],
): Promise<BackFill> {
  const from = new Date(at.now.getTime() - at.windowMs);
  const ask = <T>(part: keyof BackFill, request: () => Promise<T>): Promise<Asked<T>> =>
    capabilities.includes(BACK_FILL_NEEDS[part]) ? settle(request()) : Promise.resolve(NOT_ASKED);
  const [devices, latest, history, relays, fanControls] = await Promise.all([
    ask("devices", () => fetchDevices(timeoutMs, signal)),
    ask("latest", () => fetchLatestMeasurements(timeoutMs, signal)),
    ask("history", () =>
      fetchMeasurementHistory(from, at.now, timeoutMs * HISTORY_TIMEOUT_FACTOR, signal),
    ),
    ask("relays", () => fetchRelays(timeoutMs, signal)),
    ask("fanControls", () => fetchFanControls(timeoutMs, signal)),
  ]);
  return { devices, latest, history, relays, fanControls };
}

// NOT_ASKED is the outcome of a request the session may not send.
const NOT_ASKED = { status: "notAsked" } as const;

// settle turns a request into its outcome, never rejecting (one request's
// failure never hides the others').
function settle<T>(request: Promise<T>): Promise<PromiseSettledResult<T>> {
  return request.then(
    (value) => ({ status: "fulfilled", value }),
    (reason: unknown) => ({ status: "rejected", reason }),
  );
}

// isRefusedForSession reports whether any request was refused for having no
// valid session (the session has ended).
export function isRefusedForSession(b: BackFill): boolean {
  return Object.values(b).some(
    (result: Asked<unknown>) => result.status === "rejected" && isSessionRefused(result.reason),
  );
}

// withFilledGap merges a back-fill into the state, never replacing anything
// newer that was pushed while it was in flight; each failed request records
// its problem.
export function withFilledGap(state: LiveState, b: BackFill, at: Moment): LiveState {
  let next = state;
  if (b.relays.status === "fulfilled") {
    next = { ...next, relays: b.relays.value };
  }
  if (b.fanControls.status === "fulfilled") {
    next = withFanControls(next, b.fanControls.value);
  }
  if (b.devices.status === "fulfilled") {
    next = { ...next, devices: withBackFill(next.devices, b.devices.value) };
  } else if (b.devices.status === "rejected") {
    next = { ...next, problem: asError(b.devices.reason) };
  }
  if (b.latest.status === "fulfilled") {
    next = withCurrent(next, b.latest.value, at);
  } else if (b.latest.status === "rejected") {
    next = { ...next, problem: asError(b.latest.reason) };
  }
  if (b.history.status === "fulfilled") {
    return withHistory(next, b.history.value, at);
  }
  return b.history.status === "rejected"
    ? { ...next, historyProblem: asError(b.history.reason) }
    : next;
}
