import { GATEWAY_STATUSES, LATEST_MEASUREMENTS_PATH, MEASUREMENT_HISTORY_PATH } from "@/constants";
import { BackendErrorAnswer, BackendUnreachableError, UnreadableAnswerError } from "@/api/errors";
import { errorCodesJson, latestMeasurementsJson, type Measurement } from "@/api/schema";

// fetchLatestMeasurements asks the backend for the newest Measurement per
// Device and Quantity and validates the answer. Every failure is one of the
// errors in ./errors. A request that takes longer than timeoutMs counts as
// unreachable. The path is same-origin: nginx proxies /api.
export async function fetchLatestMeasurements(
  timeoutMs: number,
  signal?: AbortSignal,
): Promise<Measurement[]> {
  return getMeasurements(LATEST_MEASUREMENTS_PATH, timeoutMs, signal);
}

// fetchMeasurementHistory asks for every Measurement in [from, to), oldest
// first, with the same validation and failure kinds as the latest endpoint.
export async function fetchMeasurementHistory(
  from: Date,
  to: Date,
  timeoutMs: number,
  signal?: AbortSignal,
): Promise<Measurement[]> {
  const query = new URLSearchParams({ from: from.toISOString(), to: to.toISOString() });
  return getMeasurements(`${MEASUREMENT_HISTORY_PATH}?${query.toString()}`, timeoutMs, signal);
}

// getMeasurements fetches a list of Measurements and validates it.
async function getMeasurements(
  path: string,
  timeoutMs: number,
  signal?: AbortSignal,
): Promise<Measurement[]> {
  const response = await request(path, timeoutMs, signal);
  if (isGatewayFailure(response)) {
    throw new BackendUnreachableError();
  }
  if (!response.ok) {
    throw new BackendErrorAnswer(response.status, await errorCodes(response));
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
