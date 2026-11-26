import { LATEST_MEASUREMENTS_PATH, MEASUREMENT_HISTORY_PATH } from "@/api/constants";
import { getValidated } from "@/api/http";
import { latestMeasurementsJson, type Measurement } from "@/api/schema";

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
  return getValidated(path, latestMeasurementsJson, timeoutMs, signal);
}
