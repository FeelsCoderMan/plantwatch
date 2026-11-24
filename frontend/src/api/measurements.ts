import { GATEWAY_STATUSES, LATEST_MEASUREMENTS_PATH } from "../constants";
import { BackendErrorAnswer, BackendUnreachableError, UnreadableAnswerError } from "./errors";
import { latestMeasurementsJson, type Measurement } from "./schema";

// fetchLatestMeasurements asks the backend for the newest Measurement per
// Device and Quantity and validates the answer. Every failure is one of the
// errors in ./errors. A request that takes longer than timeoutMs counts as
// unreachable. The path is same-origin: nginx proxies /api.
export async function fetchLatestMeasurements(
  timeoutMs: number,
  signal?: AbortSignal,
): Promise<Measurement[]> {
  const response = await request(LATEST_MEASUREMENTS_PATH, timeoutMs, signal);
  if (isGatewayFailure(response)) {
    throw new BackendUnreachableError();
  }
  if (!response.ok) {
    throw new BackendErrorAnswer(response.status);
  }
  const parsed = latestMeasurementsJson.safeParse(await readJson(response));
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

async function readJson(response: Response): Promise<unknown> {
  try {
    return await response.json();
  } catch (cause) {
    throw new UnreadableAnswerError({ cause });
  }
}
