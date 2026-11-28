import { asError, BackendUnreachableError, isSessionRefused } from "@/api/errors";
import { fetchEvents } from "@/api/events";
import { readLiveMessage, type LiveMessage } from "@/api/live";
import type { Capability, Channel, FanControl, Session } from "@/api/schema";
import { fetchSession, onSessionRenewed } from "@/api/session";
import type { Backoff } from "@/live/backoff";
import { fetchBackFill, isRefusedForSession, withFilledGap } from "@/live/backFill";
import { LiveConnection } from "@/live/connection";
import { renewWithBackoff } from "@/live/renewal";
import { EVENTS_SHOWN, LIVE_CAPABILITIES, TREND_WINDOW_MS } from "@/live/constants";
import { withEvents } from "@/live/events";
import {
  applyMessage,
  initialState,
  withChannel,
  withFanControl,
  type Connection,
  type LiveState,
  type Moment,
} from "@/live/state";
import { Store } from "@/live/store";

export type { Connection, LiveState } from "@/live/state";

export type LiveOptions = {
  requestTimeoutMs: number; // time limit for the WebSocket handshake and each back-fill request
  windowMs: number; // how far back the Trends reach
  backoff: Backoff; // waits between reconnect attempts
  // Called once when the session has ended (a refresh refused after a 401 or
  // a 4401, or a failed reconnect whose session check is refused); the feed
  // stops itself first.
  onSessionEnded?: () => void;
};

// liveOptions builds the options for one console's timings; the Trend window
// is always TREND_WINDOW_MS.
export function liveOptions(requestTimeoutMs: number, backoff: Backoff): LiveOptions {
  return { requestTimeoutMs, windowMs: TREND_WINDOW_MS, backoff };
}

// LiveFeed is the facade over the console's live data: a LiveConnection that
// keeps one WebSocket open (reconnecting with backoff), a back-fill on every
// connect so nothing pushed while it was away is missing, and a Store whose
// state only the pure reducers in state.ts and backFill.ts change. Pushes that
// arrive during a back-fill are merged, never overwritten by older values.
// React reads it through subscribe/getState (useSyncExternalStore).
export class LiveFeed {
  private readonly store = new Store<LiveState>(initialState);
  private readonly connection: LiveConnection;
  private readonly options: LiveOptions;
  private backFill: AbortController | undefined;
  private eventsFill: AbortController | undefined;
  private eventsWanted = false; // the Events tab has been opened: fetch them, and again on every reconnect
  private running = false;
  private stopRenewals: (() => void) | undefined; // stops hearing about renewed sessions
  private stopRenewing: (() => void) | undefined; // stops a refresh being retried after a 4401
  private capabilities: readonly Capability[]; // the session's, kept current by every renewal

  // The session's Capabilities decide whether it may watch at all, and what
  // each back-fill asks for.
  constructor(options: LiveOptions, capabilities: readonly Capability[]) {
    this.options = options;
    this.capabilities = capabilities;
    this.connection = new LiveConnection(options.requestTimeoutMs, options.backoff, {
      onOpen: () => {
        this.update((s) => ({ ...s, connection: "live" }));
        void this.fillGap();
      },
      onMessage: (raw) => {
        this.receive(raw);
      },
      onLost: (opened) => {
        this.lose(opened);
      },
      onSessionExpired: () => {
        this.renewAfterExpiry();
      },
    });
  }

  readonly subscribe = this.store.subscribe;

  readonly getState = this.store.getState;

  // start connects, unless the session may watch nothing the stream carries;
  // calling it after stop connects again. From now on every renewed session
  // reconnects with its new access token.
  start(): void {
    this.running = true;
    this.stopRenewals ??= onSessionRenewed((session) => {
      this.renewed(session);
    });
    if (!canWatchLive(this.capabilities)) {
      this.disallow();
      return;
    }
    this.connection.open();
  }

  // stop closes the connection and cancels any back-fill or pending retry.
  stop(): void {
    this.running = false;
    this.stopRenewals?.();
    this.stopRenewals = undefined;
    this.stopRenewing?.();
    this.connection.close();
    this.backFill?.abort();
    this.eventsFill?.abort();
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

  // confirmFanControl shows a rule's settings as saved, unless newer
  // ones are already shown (a push and a save's answer may arrive either way round).
  confirmFanControl(saved: FanControl): void {
    this.update((s) => withFanControl(s, saved));
  }

  // confirmChannel shows a state the relay card just confirmed, without
  // waiting for its relay_states push.
  confirmChannel(confirmed: Channel): void {
    this.update((s) => withChannel(s, confirmed));
  }

  // renewed reconnects with a renewed session's new access token, a planned
  // reconnect: it back-fills like any other, and the status stays live. A
  // session that can no longer watch live updates stops them instead.
  private renewed(session: Session): void {
    if (!this.running) {
      return;
    }
    this.capabilities = session.capabilities;
    if (!canWatchLive(this.capabilities)) {
      this.disallow();
      return;
    }
    this.update((s) => ({ ...s, connection: afterAllowed(s.connection) }));
    this.connection.close();
    this.connection.open();
  }

  // renewAfterExpiry refreshes the session after the live connection closed
  // for an expired access token; success reconnects (renewed). Only a refused
  // refresh ends the session; an unreachable one is tried again with backoff.
  private renewAfterExpiry(): void {
    this.stopRenewing?.();
    this.stopRenewing = renewWithBackoff(this.options.requestTimeoutMs, this.options.backoff, {
      onEnded: () => {
        this.endSession();
      },
      onUnreachable: (error) => {
        this.update((s) => ({
          ...s,
          connection: afterClose(s.connection),
          problem: asError(error),
        }));
      },
    });
  }

  // disallow stops live updates for a session that may not watch them.
  private disallow(): void {
    this.connection.close();
    this.backFill?.abort();
    this.update((s) => ({ ...s, connection: "notAllowed" }));
  }

  // lose reports the closed connection (the connection retries by itself). A
  // connection that never opened means the backend is unreachable.
  private lose(opened: boolean): void {
    this.backFill?.abort();
    this.update((s) => ({
      ...s,
      connection: afterClose(s.connection),
      ...(opened ? {} : { problem: new BackendUnreachableError() }),
    }));
    if (!opened) {
      void this.checkSession(); // the handshake can't say why it failed; an ended session is one reason
    }
  }

  // fillGap back-fills what a reconnect may have missed and merges it with
  // whatever was pushed meanwhile.
  private async fillGap(): Promise<void> {
    if (this.eventsWanted) {
      void this.fillEvents();
    }
    this.backFill?.abort();
    const controller = new AbortController();
    this.backFill = controller;
    const filled = await fetchBackFill(
      this.moment(),
      this.options.requestTimeoutMs,
      controller.signal,
      this.capabilities,
    );
    if (controller.signal.aborted) {
      return;
    }
    if (isRefusedForSession(filled)) {
      this.endSession();
      return;
    }
    this.update((s) => withFilledGap(s, filled, this.moment()));
  }

  // receive applies one pushed message; an unreadable one is a problem.
  private receive(raw: unknown): void {
    let message: LiveMessage | undefined;
    try {
      message = readLiveMessage(raw);
    } catch (error) {
      this.update((s) => ({ ...s, problem: asError(error) }));
      return;
    }
    if (message) {
      const read = message;
      this.update((s) => applyMessage(s, read, this.moment()));
    }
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
        this.update((s) => ({
          ...s,
          events: withEvents(s.events, events),
          eventsProblem: undefined,
        }));
      }
    } catch (error) {
      if (controller.signal.aborted) {
        return;
      }
      if (isSessionRefused(error)) {
        this.endSession();
        return;
      }
      this.update((s) => ({ ...s, eventsProblem: asError(error) }));
    }
  }

  // checkSession asks whether the session is still valid, when someone is
  // listening for its end; a 401 ends it, any other failure changes nothing.
  private async checkSession(): Promise<void> {
    if (!this.options.onSessionEnded) {
      return;
    }
    try {
      const session = await fetchSession(this.options.requestTimeoutMs);
      this.capabilities = session.capabilities;
      if (isShutOut(this.capabilities, this.running)) {
        this.disallow(); // the handshake was refused for a missing Capability
      }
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

  // moment is now, with the Trend window the reducers trim to.
  private moment(): Moment {
    return { now: new Date(), windowMs: this.options.windowMs };
  }

  // update applies change while the feed runs; a stopped feed changes nothing.
  private update(change: (state: LiveState) => LiveState): void {
    if (this.running) {
      this.store.set(change);
    }
  }
}

// afterClose is the connection state once a connection closes: still
// "connecting" if it was never live, otherwise "lost".
function afterClose(connection: Connection): Connection {
  return connection === "connecting" ? "connecting" : "lost";
}

// canWatchLive reports whether capabilities hold any one the live stream carries.
function canWatchLive(capabilities: readonly Capability[]): boolean {
  return LIVE_CAPABILITIES.some((c) => capabilities.includes(c));
}

// isShutOut reports whether a running feed's session may not watch live updates.
function isShutOut(capabilities: readonly Capability[], running: boolean): boolean {
  return running && !canWatchLive(capabilities);
}

// afterAllowed is the state a renewed, allowed session reconnects from:
// unchanged, unless live updates had been stopped (then connecting again).
function afterAllowed(connection: Connection): Connection {
  return connection === "notAllowed" ? "connecting" : connection;
}
