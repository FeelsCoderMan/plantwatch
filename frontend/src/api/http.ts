import type { z } from "zod";
import { GATEWAY_STATUSES } from "@/constants";
import { BackendErrorAnswer, BackendUnreachableError, UnreadableAnswerError } from "@/api/errors";
import { errorCodesJson } from "@/api/schema";

// getValidated fetches path (same origin: nginx proxies /api) and validates
// the answer with schema. Every failure is one of the errors in @/api/errors;
// a request slower than timeoutMs counts as unreachable.
export async function getValidated<T>(
  path: string,
  schema: z.ZodType<T>,
  timeoutMs: number,
  signal?: AbortSignal,
): Promise<T> {
  const response = await request(path, timeoutMs, signal);
  if (isGatewayFailure(response)) {
    throw new BackendUnreachableError();
  }
  if (!response.ok) {
    throw new BackendErrorAnswer(response.status, await errorCodes(response));
  }
  const parsed = schema.safeParse(await readJson(response));
  if (!parsed.success) {
    throw new UnreadableAnswerError({ cause: parsed.error });
  }
  return parsed.data;
}

async function request(path: string, timeoutMs: number, signal?: AbortSignal): Promise<Response> {
  const deadline = AbortSignal.timeout(timeoutMs);
  try {
    return await fetch(new URL(path, window.location.origin), {
      signal: signal ? AbortSignal.any([signal, deadline]) : deadline,
    });
  } catch (cause) {
    throw new BackendUnreachableError({ cause });
  }
}

// isGatewayFailure reports whether the proxy, not the backend, answered: it
// couldn't reach the backend (502) or gave up waiting for it (504).
function isGatewayFailure(response: Response): boolean {
  return GATEWAY_STATUSES.includes(response.status);
}

// errorCodes reads the error codes from an error answer's body, if it has any.
async function errorCodes(response: Response): Promise<string[]> {
  const parsed = errorCodesJson.safeParse(await readJson(response).catch(() => undefined));
  return parsed.success ? parsed.data : [];
}

async function readJson(response: Response): Promise<unknown> {
  try {
    return await response.json();
  } catch (cause) {
    throw new UnreadableAnswerError({ cause });
  }
}
