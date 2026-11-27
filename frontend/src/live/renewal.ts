import { isSessionRefused } from "@/api/errors";
import { refreshSession } from "@/api/session";
import { backoffDelay, type Backoff } from "@/live/backoff";

// RenewalHandlers say what to do when a refresh doesn't succeed.
export type RenewalHandlers = {
  onEnded: () => void; // the refresh was refused: the session is over
  onUnreachable?: (error: unknown) => void; // it couldn't be reached: tried again
};

// renewWithBackoff refreshes the session. A refused refresh ends it
// (onEnded); any other failure (the identity service unreachable) is tried
// again after the backoff's next wait, never a sign-out. A success needs
// nothing here: renewal listeners (onSessionRenewed) take the new session.
// It returns the call that stops it.
export function renewWithBackoff(
  timeoutMs: number,
  backoff: Backoff,
  handlers: RenewalHandlers,
): () => void {
  let stopped = false;
  let retry: ReturnType<typeof setTimeout> | undefined;
  const attempt = (n: number) => {
    refreshSession(timeoutMs).catch((error: unknown) => {
      if (stopped) {
        return;
      }
      if (isSessionRefused(error)) {
        handlers.onEnded();
        return;
      }
      handlers.onUnreachable?.(error);
      retry = setTimeout(
        () => {
          attempt(n + 1);
        },
        backoffDelay(n, backoff, Math.random),
      );
    });
  };
  attempt(0);
  return () => {
    stopped = true;
    clearTimeout(retry);
  };
}
