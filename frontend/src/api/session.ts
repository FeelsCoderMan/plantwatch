import { LOGIN_PATH, LOGOUT_PATH, ME_PATH, REFRESH_PATH } from "@/api/constants";
import { getValidated, post, postValidated } from "@/api/http";
import { sessionJson, type Capability, type Session } from "@/api/schema";

// fetchSession asks who is signed in; with no valid session it fails with a
// 401 (isSessionRefused).
export async function fetchSession(timeoutMs: number, signal?: AbortSignal): Promise<Session> {
  return getValidated(ME_PATH, sessionJson, timeoutMs, signal);
}

// signIn starts a session; the identity service keeps it in HttpOnly cookies
// this code never sees (ADR 0009, ADR 0011). Wrong credentials fail with a 401.
export async function signIn(
  username: string,
  password: string,
  timeoutMs: number,
): Promise<Session> {
  return postValidated(LOGIN_PATH, { username, password }, sessionJson, timeoutMs);
}

// signOut ends the session: only the identity service can clear the cookies.
export async function signOut(timeoutMs: number): Promise<void> {
  await post(LOGOUT_PATH, timeoutMs);
}

// can reports whether the session holds capability.
export function can(session: Session, capability: Capability): boolean {
  return session.capabilities.includes(capability);
}

let inFlight: Promise<Session> | undefined;
const renewalListeners = new Set<(session: Session) => void>();

// refreshSession exchanges the refresh cookie for a new access token, with
// the user's Capabilities read again (a revoked one is gone). One refresh is
// in flight at a time: callers meanwhile share it. A refused refresh (401)
// means the session is over; anything else (unreachable) changes nothing.
export function refreshSession(timeoutMs: number): Promise<Session> {
  inFlight ??= postValidated(REFRESH_PATH, {}, sessionJson, timeoutMs)
    .then((session) => {
      for (const listener of renewalListeners) {
        listener(session);
      }
      return session;
    })
    .finally(() => {
      inFlight = undefined;
    });
  return inFlight;
}

// onSessionRenewed calls listener with every renewed session, however the
// refresh was started; it returns the call that stops it.
export function onSessionRenewed(listener: (session: Session) => void): () => void {
  renewalListeners.add(listener);
  return () => {
    renewalListeners.delete(listener);
  };
}
