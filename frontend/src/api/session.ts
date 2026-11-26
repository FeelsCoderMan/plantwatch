import { LOGIN_PATH, LOGOUT_PATH, ME_PATH } from "@/api/constants";
import { getValidated, post, postValidated } from "@/api/http";
import { sessionJson, type Capability, type Session } from "@/api/schema";

// fetchSession asks who is signed in; with no valid session it fails with a
// 401 (isSessionRefused).
export async function fetchSession(timeoutMs: number, signal?: AbortSignal): Promise<Session> {
  return getValidated(ME_PATH, sessionJson, timeoutMs, signal);
}

// signIn starts a session; the backend keeps it in an HttpOnly cookie this
// code never sees (ADR 0009). Wrong credentials fail with a 401.
export async function signIn(
  username: string,
  password: string,
  timeoutMs: number,
): Promise<Session> {
  return postValidated(LOGIN_PATH, { username, password }, sessionJson, timeoutMs);
}

// signOut ends the session: only the backend can clear the cookie.
export async function signOut(timeoutMs: number): Promise<void> {
  await post(LOGOUT_PATH, timeoutMs);
}

// can reports whether the session holds capability.
export function can(session: Session, capability: Capability): boolean {
  return session.capabilities.includes(capability);
}
