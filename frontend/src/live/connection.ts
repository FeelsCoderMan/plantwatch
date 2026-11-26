import { liveUrl } from "@/api/live";
import { backoffDelay, type Backoff } from "@/live/backoff";
import { CLOSE_SESSION_EXPIRED } from "@/live/constants";

// ConnectionEvents is what a LiveConnection reports.
export type ConnectionEvents = {
  onOpen: () => void; // connected (again)
  onMessage: (raw: unknown) => void; // one pushed message, still unread
  onLost: (opened: boolean) => void; // closed; opened is false when it never connected
  onSessionExpired: () => void; // closed because the session ended: no reconnect
};

// LiveConnection keeps one WebSocket open: a handshake slower than the
// request time limit is given up, and a lost connection is retried with
// jittered exponential backoff, until close.
export class LiveConnection {
  private socket: WebSocket | undefined;
  private handshake: ReturnType<typeof setTimeout> | undefined;
  private retry: ReturnType<typeof setTimeout> | undefined;
  private failedAttempts = 0;
  private active = false;

  constructor(
    private readonly timeoutMs: number,
    private readonly backoff: Backoff,
    private readonly events: ConnectionEvents,
  ) {}

  // open connects; calling it after close connects again.
  open(): void {
    this.active = true;
    this.connect();
  }

  // close closes the socket and cancels any pending retry.
  close(): void {
    this.active = false;
    clearTimeout(this.retry);
    clearTimeout(this.handshake);
    this.socket?.close();
    this.socket = undefined;
  }

  private connect(): void {
    const socket = new WebSocket(liveUrl());
    this.socket = socket;
    let opened = false;
    this.handshake = setTimeout(() => {
      socket.close(); // a handshake that takes too long is given up, like a slow request
    }, this.timeoutMs);
    socket.onopen = () => {
      clearTimeout(this.handshake);
      opened = true;
      this.failedAttempts = 0;
      this.events.onOpen();
    };
    socket.onmessage = (event) => {
      this.events.onMessage(event.data);
    };
    socket.onclose = (event) => {
      clearTimeout(this.handshake);
      if (!this.isCurrent(socket)) {
        return;
      }
      if (event.code === CLOSE_SESSION_EXPIRED) {
        this.events.onSessionExpired();
        return;
      }
      this.events.onLost(opened);
      this.scheduleRetry();
    };
  }

  // scheduleRetry connects again after the backoff's next wait.
  private scheduleRetry(): void {
    if (!this.active) {
      return; // onLost may have closed it (an ended session)
    }
    const wait = backoffDelay(this.failedAttempts, this.backoff, Math.random);
    this.failedAttempts++;
    this.retry = setTimeout(() => {
      this.connect();
    }, wait);
  }

  private isCurrent(socket: WebSocket): boolean {
    return this.active && socket === this.socket;
  }
}
