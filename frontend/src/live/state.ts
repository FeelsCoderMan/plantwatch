import {
  LIVE_TYPE_DEVICE_STATUS,
  LIVE_TYPE_EVENT,
  LIVE_TYPE_FAN_CONTROL,
  LIVE_TYPE_MEASUREMENTS,
  LIVE_TYPE_RELAY_STATES,
} from "@/api/constants";
import type { LiveMessage } from "@/api/live";
import type { AuditEvent, Channel, DeviceHealth, FanControl, Measurement } from "@/api/schema";
import { withDevice } from "@/live/devices";
import { withEvents } from "@/live/events";
import { newestPerSeries, uniqueSince } from "@/live/measurements";

// Connection is where the console stands with the live stream; notAllowed:
// the session lacks a Capability the stream needs, so no connection is
// attempted (the stream isn't filtered per Capability yet).
export type Connection = "connecting" | "live" | "lost" | "notAllowed";

// LiveState is everything the console shows about the Devices. It survives
// disconnects: values stay on screen and go Stale by age.
export type LiveState = {
  connection: Connection;
  latest: Measurement[] | undefined; // newest per Device and Quantity; undefined until first known
  devices: DeviceHealth[] | undefined; // every Device's health; undefined until first known
  relays: Channel[] | undefined; // every relay card Channel; undefined until first known
  fanControls: FanControl[] | undefined; // every Fan control rule's settings, in configured order; undefined until first known
  events: AuditEvent[]; // the newest Events, newest first: pushed live, plus fetched once the Events tab asks
  eventsProblem: Error | undefined; // why the latest Events fetch failed
  recent: Measurement[]; // every Measurement in the Trend window, oldest first
  problem: Error | undefined; // why the latest back-fill or connection attempt failed
  historyProblem: Error | undefined; // why the Trend back-fill failed
  updatedAt: Date | undefined; // when Measurements last arrived (pushed or back-filled)
};

// initialState is the console before anything has arrived: connecting, nothing known.
export const initialState: LiveState = {
  connection: "connecting",
  latest: undefined,
  devices: undefined,
  relays: undefined,
  fanControls: undefined,
  events: [],
  eventsProblem: undefined,
  recent: [],
  problem: undefined,
  historyProblem: undefined,
  updatedAt: undefined,
};

// Moment is when a change is applied, and how far back the Trend window reaches.
export type Moment = { now: Date; windowMs: number };

// Handler applies one kind of live message to the state.
type Handler<T extends LiveMessage["type"]> = (
  state: LiveState,
  message: Extract<LiveMessage, { type: T }>,
  at: Moment,
) => LiveState;

// ON_MESSAGE is what each live message does to the state: one entry per
// message type (a handler table: the compiler fails if a type is missing).
const ON_MESSAGE = {
  [LIVE_TYPE_MEASUREMENTS]: (state, m, at) => withCurrent(state, m.measurements, at),
  [LIVE_TYPE_DEVICE_STATUS]: (state, m) => ({
    ...state,
    devices: withDevice(state.devices ?? [], m.device),
  }),
  [LIVE_TYPE_RELAY_STATES]: (state, m) => ({ ...state, relays: m.channels }),
  [LIVE_TYPE_EVENT]: (state, m) => ({ ...state, events: withEvents(state.events, [m.event]) }),
  [LIVE_TYPE_FAN_CONTROL]: (state, m) => withFanControl(state, m.fanControl),
} satisfies { [T in LiveMessage["type"]]: Handler<T> };

// applyMessage is the live state's reducer: the state after message arrives at.
export function applyMessage(state: LiveState, message: LiveMessage, at: Moment): LiveState {
  const handle = ON_MESSAGE[message.type] as Handler<LiveMessage["type"]>;
  return handle(state, message, at);
}

// withCurrent merges current values: into the latest values (newest wins per
// series, so an older back-fill never replaces a newer push) and into the
// Trend window. Values are current again, so any problem is over.
export function withCurrent(state: LiveState, measurements: Measurement[], at: Moment): LiveState {
  return {
    ...state,
    problem: undefined,
    latest: newestPerSeries([...(state.latest ?? []), ...measurements]),
    ...withRecent(state, measurements, at),
  };
}

// withHistory merges past values into the Trend window only; the history
// back-fill has succeeded, so its problem is over.
export function withHistory(state: LiveState, measurements: Measurement[], at: Moment): LiveState {
  return { ...state, historyProblem: undefined, ...withRecent(state, measurements, at) };
}

// withFanControl shows a rule's settings, unless newer ones of that rule are
// already shown (a push and a save's answer may arrive either way round).
// Versions count per rule, so only the same rule's are compared.
export function withFanControl(state: LiveState, saved: FanControl): LiveState {
  const shown = state.fanControls ?? [];
  const current = shown.find((f) => f.rule === saved.rule);
  if (isOlderThan(saved, current)) {
    return state;
  }
  const fanControls = current
    ? shown.map((f) => (f.rule === saved.rule ? saved : f))
    : [...shown, saved];
  return { ...state, fanControls };
}

// withFanControls shows every rule's settings read at once (the back-fill),
// each unless newer ones of that rule are already shown.
export function withFanControls(state: LiveState, all: FanControl[]): LiveState {
  return all.reduce(withFanControl, { ...state, fanControls: state.fanControls ?? [] });
}

// withChannel shows a state the relay card just confirmed, without waiting
// for its relay_states push.
export function withChannel(state: LiveState, confirmed: Channel): LiveState {
  const relays = state.relays?.map((c) => (c.number === confirmed.number ? confirmed : c));
  return { ...state, relays };
}

// withRecent is the Trend window with measurements added, each once, and
// everything older than the window dropped, so memory stays bounded.
function withRecent(
  state: LiveState,
  measurements: Measurement[],
  at: Moment,
): Pick<LiveState, "recent" | "updatedAt"> {
  const windowStart = new Date(at.now.getTime() - at.windowMs);
  return {
    recent: uniqueSince([...state.recent, ...measurements], windowStart),
    updatedAt: at.now,
  };
}

// isOlderThan reports whether settings is an older save of its rule than the one shown.
function isOlderThan(settings: FanControl, shown: FanControl | undefined): boolean {
  return shown !== undefined && shown.version > settings.version;
}
