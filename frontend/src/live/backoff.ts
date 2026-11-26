// Backoff bounds the waits between reconnect attempts.
export type Backoff = { initialMs: number; maxMs: number };

// backoffDelay is the wait before retry number `attempt` (0 for the first):
// initialMs doubled per earlier attempt, capped at maxMs, then jittered to
// between half and all of that, so consoles that lost the backend together
// don't all come back at the same instant. random returns [0, 1).
export function backoffDelay(attempt: number, backoff: Backoff, random: () => number): number {
  const ceiling = Math.min(backoff.maxMs, backoff.initialMs * 2 ** attempt);
  return ceiling / 2 + (random() * ceiling) / 2;
}
