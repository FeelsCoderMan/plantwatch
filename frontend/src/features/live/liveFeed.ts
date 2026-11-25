import {
  CLOSE_SESSION_EXPIRED,
  LIVE_TYPE_DEVICE_STATUS,
  LIVE_TYPE_EVENT,
  LIVE_TYPE_FAN_CONTROL,
  LIVE_TYPE_MEASUREMENTS,
  LIVE_TYPE_RELAY_STATES,
  EVENTS_SHOWN,
} from "@/constants";
import { asError, BackendUnreachableError, isSessionRefused } from "@/api/errors";
import { fetchSession } from "@/api/session";
import { fetchDevices } from "@/api/devices";
import { fetchEvents } from "@/api/events";
import { fetchFanControl } from "@/api/fanControl";
import { fetchRelays } from "@/api/relays";
import { readLiveMessage, liveUrl, type LiveMessage } from "@/api/live";
import { fetchLatestMeasurements, fetchMeasurementHistory } from "@/api/measurements";
import type { AuditEvent, Channel, DeviceHealth, FanControl, Measurement } from "@/api/schema";
import { withEvents } from "@/features/events/log";
import { withBackFill } from "@/features/devices/health";
import { newestPerSeries } from "@/features/live/latest";
import { backoffDelay, type Backoff } from "@/features/live/backoff";
import { TREND_WINDOW_MS } from "@/features/trends/constants";
import { uniqueSince } from "@/features/trends/points";

// Connection is where the console stands with the live stream.
export type Connection = "connecting" | "live" | "lost";

// LiveState is everything the console shows about the Devices. It survives
// disconnects: values stay on screen and go Stale by age.
export type LiveState = {
  connection: Connection;
  latest: Measurement[] | undefined; // newest per Device and Quantity; undefined until first known
  devices: DeviceHealth[] | undefined; // every Device's health; undefined until first known
  relays: Channel[] | undefined; // every relay card Channel; undefined until first known
  fanControl: FanControl | undefined; // Fan control's settings; undefined until first known
  events: AuditEvent[]; // the newest Events, newest first: pushed live, plus fetched once the Events tab asks
  eventsProblem: Error | undefined; // why the latest Events fetch failed
  recent: Measurement[]; // every Measurement in the Trend window, oldest first
  problem: Error | undefined; // why the latest back-fill or connection attempt failed
  historyProblem: Error | undefined; // why the Trend back-fill failed
  updatedAt: Date | undefined; // when the backend last sent anything
};

export type LiveOptions = {
  requestTimeoutMs: number; // time limit for the WebSocket handshake and each back-fill request
  windowMs: number; // how far back the Trends reach
  backoff: Backoff; // waits between reconnect attempts
  // Called once when the session has ended (a request refused with 401, the
  // live connection closed with 4401, or a failed reconnect whose session
  // check is refused); the feed stops itself first.
  onSessionEnded?: () => void;
};

// liveOptions builds the options for one console's timings; the Trend window
// is always TREND_WINDOW_MS.
export function liveOptions(requestTimeoutMs: number, backoff: Backoff): LiveOptions {
  return { requestTimeoutMs, windowMs: TREND_WINDOW_MS, backoff };
}

const initialState: LiveState = {
  connection: "connecting",
  latest: undefined,
  devices: undefined,
  relays: undefined,
  fanControl: undefined,
  events: [],
  eventsProblem: undefined,
  recent: [],
  problem: undefined,
  historyProblem: undefined,
  updatedAt: undefined,
};

// LiveFeed keeps one WebSocket to the backend open for as long as it runs.
// On every connect it back-fills (Device health, latest values and the Trend window) over
// REST, so nothing pushed while it was away is missing; pushes that arrive
// meanwhile are merged, never overwritten by older back-filled values. When
// the connection is lost it reconnects with jittered exponential backoff.
// React reads it through subscribe/getState (useSyncExternalStore).
export class LiveFeed {
  private state: LiveState = initialState;
  private readonly listeners = new Set<() => void>();
  private readonly options: LiveOptions;
  private socket: WebSocket | undefined;
  private backFill: AbortController | undefined;
  private eventsFill: AbortController | undefined;
  private eventsWanted = false; // the Events tab has been opened: fetch them, and again on every reconnect
  private retry: ReturnType<typeof setTimeout> | undefined;
  private handshake: ReturnType<typeof setTimeout> | undefined;
  private failedAttempts = 0;
  private running = false;

  constructor(options: LiveOptions) {
    this.options = options;
  }

  readonly subscribe = (listener: () => void): (() => void) => {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  };

  readonly getState = (): LiveState => this.state;

  // start connects; calling it after stop connects again.
  start(): void {
    this.running = true;
    this.connect();
  }

  // stop closes the connection and cancels any back-fill or pending retry.
  stop(): void {
    this.running = false;
    clearTimeout(this.retry);
    clearTimeout(this.handshake);
    this.backFill?.abort();
    this.eventsFill?.abort();
    this.socket?.close();
    this.socket = undefined;
  }

  private connect(): void {
    const socket = new WebSocket(liveUrl());
    this.socket = socket;
    let opened = false;
    // A handshake that takes too long is given up, like a slow request.
    this.handshake = setTimeout(() => {
      socket.close();
    }, this.options.requestTimeoutMs);
    socket.onopen = () => {
      clearTimeout(this.handshake);
      opened = true;
      this.failedAttempts = 0;
      this.update({ connection: "live" });
      void this.fillGap();
    };
    socket.onmessage = (event) => {
      this.receive(event.data);
    };
    socket.onclose = (event) => {
      clearTimeout(this.handshake);
      if (!this.isCurrent(socket)) {
        return;
      }
      if (event.code === CLOSE_SESSION_EXPIRED) {
        this.endSession();
        return;
      }
      this.lose(opened);
    };
  }

  // lose reports the closed connection and schedules the next attempt. A
  // connection that never opened means the backend is unreachable.
  private lose(opened: boolean): void {
    this.backFill?.abort();
    this.update({
      connection: afterClose(this.state.connection),
      ...(opened ? {} : unreachable()),
    });
    if (!opened) {
      void this.checkSession(); // the handshake can't say why it failed; an ended session is one reason
    }
    const wait = backoffDelay(this.failedAttempts, this.options.backoff, Math.random);
    this.failedAttempts++;
    this.retry = setTimeout(() => {
      this.connect();
    }, wait);
  }

  // fillGap fetches the latest values and the Trend window, and merges them
  // with whatever was pushed meanwhile.
  private async fillGap(): Promise<void> {
    if (this.eventsWanted) {
      void this.fillEvents();
    }
    this.backFill?.abort();
    const controller = new AbortController();
    this.backFill = controller;
    const { requestTimeoutMs, windowMs } = this.options;
    const to = new Date();
    const from = new Date(to.getTime() - windowMs);
    const [devices, latest, history, relays, fanControl] = await Promise.allSettled([
      fetchDevices(requestTimeoutMs, controller.signal),
      fetchLatestMeasurements(requestTimeoutMs, controller.signal),
      fetchMeasurementHistory(from, to, requestTimeoutMs, controller.signal),
      fetchRelays(requestTimeoutMs, controller.signal),
      fetchFanControl(requestTimeoutMs, controller.signal),
    ]);
    if (controller.signal.aborted) {
      return;
    }
    if ([devices, latest, history, relays, fanControl].some(isRefusedForSession)) {
      this.endSession();
      return;
    }
    if (relays.status === "fulfilled") {
      this.update({ relays: relays.value });
    }
    if (fanControl.status === "fulfilled") {
      this.confirmFanControl(fanControl.value);
    }
    if (devices.status === "fulfilled") {
      this.update({ devices: withBackFill(this.state.devices, devices.value) });
    } else {
      this.update({ problem: asError(devices.reason) });
    }
    if (latest.status === "fulfilled") {
      this.addCurrent(latest.value);
    } else {
      this.update({ problem: asError(latest.reason) });
    }
    if (history.status === "fulfilled") {
      this.addHistory(history.value);
    } else {
      this.update({ historyProblem: asError(history.reason) });
    }
  }

  // receive applies one pushed message.
  private receive(raw: unknown): void {
    let message: LiveMessage | undefined;
    try {
      message = readLiveMessage(raw);
    } catch (error) {
      this.update({ problem: asError(error) });
      return;
    }
    if (message?.type === LIVE_TYPE_MEASUREMENTS) {
      this.addCurrent(message.measurements);
    } else if (message?.type === LIVE_TYPE_DEVICE_STATUS) {
      this.update({ devices: withDevice(this.state.devices ?? [], message.device) });
    } else if (message?.type === LIVE_TYPE_RELAY_STATES) {
      this.update({ relays: message.channels });
    } else if (message?.type === LIVE_TYPE_FAN_CONTROL) {
      this.confirmFanControl(message.fanControl);
    } else if (message?.type === LIVE_TYPE_EVENT) {
      this.update({ events: withEvents(this.state.events, [message.event]) });
    }
  }

  // watchEvents asks for the newest Events, the first time it is called
  // (the Events tab opening); from then on every reconnect fetches them again,
  // so Events pushed while the console was away are never missing.
  watchEvents(): void {
    if (this.eventsWanted) {
      return;
    }
    this.eventsWanted = true;
    void this.fillEvents();
  }

  // fillEvents fetches the newest Events and merges them with those pushed;
  // a refused session ends it, like any other back-fill.
  private async fillEvents(): Promise<void> {
    this.eventsFill?.abort();
    const controller = new AbortController();
    this.eventsFill = controller;
    try {
      const events = await fetchEvents(
        EVENTS_SHOWN,
        this.options.requestTimeoutMs,
        controller.signal,
      );
      if (!controller.signal.aborted) {
        this.update({ events: withEvents(this.state.events, events), eventsProblem: undefined });
      }
    } catch (error) {
      if (controller.signal.aborted) {
        return;
      }
      if (isSessionRefused(error)) {
        this.endSession();
        return;
      }
      this.update({ eventsProblem: asError(error) });
    }
  }

  // confirmFanControl shows Fan control's settings as saved, unless newer
  // ones are already shown (a push and a save's answer may arrive either way round).
  confirmFanControl(saved: FanControl): void {
    if (isOlderThan(saved, this.state.fanControl)) {
      return;
    }
    this.update({ fanControl: saved });
  }

  // confirmChannel shows a state the relay card just confirmed, without
  // waiting for its relay_states push.
  confirmChannel(confirmed: Channel): void {
    const relays = this.state.relays?.map((c) => (c.number === confirmed.number ? confirmed : c));
    this.update({ relays });
  }

  // addCurrent merges current values: into the latest values (newest wins
  // per series, so an older back-fill never replaces a newer push) and into
  // the Trend window. Values are current again, so any problem is over.
  private addCurrent(measurements: Measurement[]): void {
    this.update({
      problem: undefined,
      latest: newestPerSeries([...(this.state.latest ?? []), ...measurements]),
      ...this.withRecent(measurements),
    });
  }

  // addHistory merges past values into the Trend window only; the history
  // back-fill has succeeded, so its problem is over.
  private addHistory(measurements: Measurement[]): void {
    this.update({ historyProblem: undefined, ...this.withRecent(measurements) });
  }

  // withRecent is the Trend window with measurements added, each once, and
  // everything older than the window dropped, so memory stays bounded.
  private withRecent(measurements: Measurement[]): Pick<LiveState, "recent" | "updatedAt"> {
    const now = new Date();
    const windowStart = new Date(now.getTime() - this.options.windowMs);
    return {
      recent: uniqueSince([...this.state.recent, ...measurements], windowStart),
      updatedAt: now,
    };
  }

  // checkSession asks whether the session is still valid, when someone is
  // listening for its end; a 401 ends it, any other failure changes nothing.
  private async checkSession(): Promise<void> {
    if (!this.options.onSessionEnded) {
      return;
    }
    try {
      await fetchSession(this.options.requestTimeoutMs);
    } catch (error) {
      if (isSessionRefused(error) && this.running) {
        this.endSession();
      }
    }
  }

  // endSession stops the feed and says the session is over.
  private endSession(): void {
    this.stop();
    this.options.onSessionEnded?.();
  }

  private update(change: Partial<LiveState>): void {
    if (!this.running) {
      return;
    }
    this.state = { ...this.state, ...change };
    for (const listener of this.listeners) {
      listener();
    }
  }

  private isCurrent(socket: WebSocket): boolean {
    return this.running && socket === this.socket;
  }
}

// withDevice replaces one Device's health in the list, or adds it.
function withDevice(devices: DeviceHealth[], changed: DeviceHealth): DeviceHealth[] {
  if (!isListed(devices, changed.device)) {
    return [...devices, changed];
  }
  return devices.map((d) => (d.device === changed.device ? changed : d));
}

// isListed reports whether the list already holds device.
function isListed(devices: DeviceHealth[], device: string): boolean {
  return devices.some((d) => d.device === device);
}

// isRefusedForSession reports whether a back-fill request was refused for
// having no valid session.
function isRefusedForSession(result: PromiseSettledResult<unknown>): boolean {
  return result.status === "rejected" && isSessionRefused(result.reason);
}

// afterClose is the connection state once a connection closes: still
// "connecting" if it was never live, otherwise "lost".
function afterClose(connection: Connection): Connection {
  return connection === "connecting" ? "connecting" : "lost";
}

// unreachable is the problem a connection that never opened reports.
function unreachable(): Pick<LiveState, "problem"> {
  return { problem: new BackendUnreachableError() };
}

// isOlderThan reports whether settings is an older save than the one shown.
function isOlderThan(settings: FanControl, shown: FanControl | undefined): boolean {
  return shown !== undefined && shown.version > settings.version;
}
