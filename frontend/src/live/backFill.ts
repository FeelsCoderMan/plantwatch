import { asError, isSessionRefused } from "@/api/errors";
import { fetchDevices } from "@/api/devices";
import { fetchFanControls } from "@/api/fanControl";
import { fetchLatestMeasurements, fetchMeasurementHistory } from "@/api/measurements";
import { fetchRelays } from "@/api/relays";
import type { Channel, DeviceHealth, FanControl, Measurement } from "@/api/schema";
import { HISTORY_TIMEOUT_FACTOR } from "@/live/constants";
import { withBackFill } from "@/live/devices";
import {
  withCurrent,
  withFanControls,
  withHistory,
  type LiveState,
  type Moment,
} from "@/live/state";

// BackFill is what one back-fill fetched: each request's outcome, kept apart
// so one failing request never hides what the others brought.
export type BackFill = {
  devices: PromiseSettledResult<DeviceHealth[]>;
  latest: PromiseSettledResult<Measurement[]>;
  history: PromiseSettledResult<Measurement[]>;
  relays: PromiseSettledResult<Channel[]>;
  fanControls: PromiseSettledResult<FanControl[]>;
};

// fetchBackFill asks, all at once, for everything a reconnect may have missed:
// Device health, the latest values, the Trend window, the relays and Fan control.
export async function fetchBackFill(
  at: Moment,
  timeoutMs: number,
  signal: AbortSignal,
): Promise<BackFill> {
  const from = new Date(at.now.getTime() - at.windowMs);
  const [devices, latest, history, relays, fanControls] = await Promise.allSettled([
    fetchDevices(timeoutMs, signal),
    fetchLatestMeasurements(timeoutMs, signal),
    fetchMeasurementHistory(from, at.now, timeoutMs * HISTORY_TIMEOUT_FACTOR, signal),
    fetchRelays(timeoutMs, signal),
    fetchFanControls(timeoutMs, signal),
  ]);
  return { devices, latest, history, relays, fanControls };
}

// isRefusedForSession reports whether any request was refused for having no
// valid session (the session has ended).
export function isRefusedForSession(b: BackFill): boolean {
  return Object.values(b).some(
    (result: PromiseSettledResult<unknown>) =>
      result.status === "rejected" && isSessionRefused(result.reason),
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
  next =
    b.devices.status === "fulfilled"
      ? { ...next, devices: withBackFill(next.devices, b.devices.value) }
      : { ...next, problem: asError(b.devices.reason) };
  next =
    b.latest.status === "fulfilled"
      ? withCurrent(next, b.latest.value, at)
      : { ...next, problem: asError(b.latest.reason) };
  return b.history.status === "fulfilled"
    ? withHistory(next, b.history.value, at)
    : { ...next, historyProblem: asError(b.history.reason) };
}
