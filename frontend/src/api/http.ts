import type { z } from "zod";
import { AUTH_PATH_PREFIX, GATEWAY_STATUSES, UNAUTHORIZED_STATUS } from "@/api/constants";
import {
  BackendErrorAnswer,
  BackendUnreachableError,
  isSessionRefused,
  UnreadableAnswerError,
} from "@/api/errors";
import { problemsJson, type Problem } from "@/api/schema";

// getValidated fetches path (same origin: nginx proxies /api; the session
// cookie travels with it) and validates
// the answer with schema. Every failure is one of the errors in @/api/errors;
// a request slower than timeoutMs counts as unreachable.
export async function getValidated<T>(
  path: string,
  schema: z.ZodType<T>,
  timeoutMs: number,
  signal?: AbortSignal,
): Promise<T> {
  return validated(await answered(path, { method: "GET" }, timeoutMs, signal), schema);
}

// Answer is a successful response, with the signal that still limits reading it.
type Answer = { response: Response; signal: AbortSignal };

// postValidated sends body as JSON and validates the answer with schema,
// with the same failure kinds as getValidated.
export async function postValidated<T>(
  path: string,
  body: unknown,
  schema: z.ZodType<T>,
  timeoutMs: number,
): Promise<T> {
  return sendValidated("POST", path, body, schema, timeoutMs);
}

// putValidated is postValidated with PUT (replacing a setting).
export async function putValidated<T>(
  path: string,
  body: unknown,
  schema: z.ZodType<T>,
  timeoutMs: number,
): Promise<T> {
  return sendValidated("PUT", path, body, schema, timeoutMs);
}

async function sendValidated<T>(
  method: string,
  path: string,
  body: unknown,
  schema: z.ZodType<T>,
  timeoutMs: number,
): Promise<T> {
  return validated(await answered(path, jsonInit(method, body), timeoutMs), schema);
}

// jsonInit is a request sending body as JSON.
function jsonInit(method: string, body: unknown): RequestInit {
  return { method, body: JSON.stringify(body), headers: { "Content-Type": "application/json" } };
}

// postNoAnswer sends body as JSON in a POST whose answer carries nothing (204).
export async function postNoAnswer(path: string, body: unknown, timeoutMs: number): Promise<void> {
  await answered(path, jsonInit("POST", body), timeoutMs);
}

// post sends a bodiless POST whose answer carries nothing (e.g. 204).
export async function post(path: string, timeoutMs: number): Promise<void> {
  await answered(path, { method: "POST" }, timeoutMs);
}

// Renewer gets a fresh session (a new access token in its cookie). It is
// set by @/api/session, which this module can't import (it uses this one).
export type Renewer = (timeoutMs: number) => Promise<unknown>;

let renewer: Renewer | undefined;

// setSessionRenewer installs how a request refused for an expired access
// token gets a fresh session before its one retry.
export function setSessionRenewer(renew: Renewer | undefined): void {
  renewer = renew;
}

// answered makes one request and turns every failure into one of the errors
// in @/api/errors; only a successful answer comes back. The time limit covers
// the whole exchange: the body too, not just until it starts arriving. A 401
// (the access token expired) gets one refresh, then one retry; only if the
// refresh is refused does the 401 stand, and an unreachable identity service
// is said as such.
async function answered(
  path: string,
  init: RequestInit,
  timeoutMs: number,
  signal?: AbortSignal,
): Promise<Answer> {
  let answer = await attempt(path, init, timeoutMs, signal);
  if (isRenewable(path, answer.response) && (await renewed(timeoutMs))) {
    answer = await attempt(path, init, timeoutMs, signal);
  }
  const { response } = answer;
  if (response.ok) {
    return answer;
  }
  const problems = await problemsOf(response);
  if (isGatewayFailure(response, problems)) {
    throw new BackendUnreachableError();
  }
  throw new BackendErrorAnswer(response.status, problems);
}

// validated reads a successful answer and checks it with schema.
async function validated<T>(answer: Answer, schema: z.ZodType<T>): Promise<T> {
  const parsed = schema.safeParse(await readJson(answer));
  if (!parsed.success) {
    throw new UnreadableAnswerError({ cause: parsed.error });
  }
  return parsed.data;
}

// attempt makes the request once, within timeoutMs (and signal).
async function attempt(
  path: string,
  init: RequestInit,
  timeoutMs: number,
  signal?: AbortSignal,
): Promise<Answer> {
  const deadline = AbortSignal.timeout(timeoutMs);
  const limit = signal ? AbortSignal.any([signal, deadline]) : deadline;
  return { response: await request(path, init, limit), signal: limit };
}

// isRenewable reports whether a refused answer may be an expired access
// token worth one refresh: a 401 from anything but the session endpoints.
function isRenewable(path: string, response: Response): boolean {
  return (
    renewer !== undefined &&
    response.status === UNAUTHORIZED_STATUS &&
    !path.startsWith(AUTH_PATH_PREFIX)
  );
}

// renewed gets a fresh session: true when it did, false when the refresh was
// refused (the session is over). Any other failure (unreachable) is thrown.
async function renewed(timeoutMs: number): Promise<boolean> {
  try {
    await renewer?.(timeoutMs);
    return true;
  } catch (error) {
    if (isSessionRefused(error)) {
      return false;
    }
    throw error;
  }
}

async function request(path: string, init: RequestInit, signal: AbortSignal): Promise<Response> {
  try {
    return await fetch(new URL(path, window.location.origin), { ...init, signal });
  } catch (cause) {
    throw new BackendUnreachableError({ cause });
  }
}

// isGatewayFailure reports whether the proxy, not the backend, answered: it
// couldn't reach the backend (502) or gave up waiting for it (504). The
// backend's own 502 (a Device that failed a command) always carries an error
// code; the proxy's never does.
function isGatewayFailure(response: Response, problems: Problem[]): boolean {
  return GATEWAY_STATUSES.includes(response.status) && !hasProblems(problems);
}

// hasProblems reports whether an error answer named what went wrong.
function hasProblems(problems: Problem[]): boolean {
  return problems.length > 0;
}

// problemsOf reads the problems (error codes, with their fields) from an
// error answer's body, if it has any.
async function problemsOf(response: Response): Promise<Problem[]> {
  const body: unknown = await response.json().catch(() => undefined); // an unreadable body names no problems
  const parsed = problemsJson.safeParse(body);
  return parsed.success ? parsed.data : [];
}

// readJson reads a successful answer's body. A read cut off by the time limit
// (or a cancel) means the server was too slow, not that the answer was bad.
async function readJson({ response, signal }: Answer): Promise<unknown> {
  try {
    return await response.json();
  } catch (cause) {
    if (signal.aborted) {
      throw new BackendUnreachableError({ cause });
    }
    throw new UnreadableAnswerError({ cause });
  }
}
