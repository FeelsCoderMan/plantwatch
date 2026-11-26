import type { z } from "zod";
import { GATEWAY_STATUSES } from "@/api/constants";
import { BackendErrorAnswer, BackendUnreachableError, UnreadableAnswerError } from "@/api/errors";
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
  const init = {
    method,
    body: JSON.stringify(body),
    headers: { "Content-Type": "application/json" },
  };
  return validated(await answered(path, init, timeoutMs), schema);
}

// post sends a bodiless POST whose answer carries nothing (e.g. 204).
export async function post(path: string, timeoutMs: number): Promise<void> {
  await answered(path, { method: "POST" }, timeoutMs);
}

// answered makes one request and turns every failure into one of the errors
// in @/api/errors; only a successful answer comes back. The time limit covers
// the whole exchange: the body too, not just until it starts arriving.
async function answered(
  path: string,
  init: RequestInit,
  timeoutMs: number,
  signal?: AbortSignal,
): Promise<Answer> {
  const deadline = AbortSignal.timeout(timeoutMs);
  const limit = signal ? AbortSignal.any([signal, deadline]) : deadline;
  const response = await request(path, init, limit);
  if (response.ok) {
    return { response, signal: limit };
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
