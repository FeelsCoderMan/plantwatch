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
// in @/api/errors; only a successful answer comes back.
async function answered(
  path: string,
  init: RequestInit,
  timeoutMs: number,
  signal?: AbortSignal,
): Promise<Response> {
  const response = await request(path, init, timeoutMs, signal);
  if (response.ok) {
    return response;
  }
  const problems = await problemsOf(response);
  if (isGatewayFailure(response, problems)) {
    throw new BackendUnreachableError();
  }
  throw new BackendErrorAnswer(response.status, problems);
}

// validated reads a successful answer and checks it with schema.
async function validated<T>(response: Response, schema: z.ZodType<T>): Promise<T> {
  const parsed = schema.safeParse(await readJson(response));
  if (!parsed.success) {
    throw new UnreadableAnswerError({ cause: parsed.error });
  }
  return parsed.data;
}

async function request(
  path: string,
  init: RequestInit,
  timeoutMs: number,
  signal?: AbortSignal,
): Promise<Response> {
  const deadline = AbortSignal.timeout(timeoutMs);
  try {
    return await fetch(new URL(path, window.location.origin), {
      ...init,
      signal: signal ? AbortSignal.any([signal, deadline]) : deadline,
    });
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
  const parsed = problemsJson.safeParse(await readJson(response).catch(() => undefined));
  return parsed.success ? parsed.data : [];
}

async function readJson(response: Response): Promise<unknown> {
  try {
    return await response.json();
  } catch (cause) {
    throw new UnreadableAnswerError({ cause });
  }
}
