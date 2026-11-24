import { useQuery, type QueryClient } from "@tanstack/react-query";
import { fetchLatestMeasurements } from "../../api/measurements";
import type { Measurement } from "../../api/schema";

// LatestOutcome is the console's standing view of the backend after the most
// recent attempt. It survives failed attempts, so the screen never falls back
// to "loading" between them (TanStack resets a never-successful query to
// pending on every refetch).
export type LatestOutcome = {
  measurements: Measurement[] | undefined; // last known; undefined until the first answer
  problem: Error | undefined; // why the most recent attempt failed, if it did
  answeredAt: Date | undefined; // when the backend last answered successfully
};

const latestKey = ["measurements", "latest"] as const;

// useLatestMeasurements polls the backend every refreshIntervalMs; a request
// slower than requestTimeoutMs fails as unreachable. `outcome` is undefined
// only until the first attempt finishes.
export function useLatestMeasurements(refreshIntervalMs: number, requestTimeoutMs: number) {
  const query = useQuery({
    queryKey: latestKey,
    queryFn: ({ signal, client }) => attempt(client, requestTimeoutMs, signal),
    refetchInterval: refreshIntervalMs,
    refetchIntervalInBackground: true, // a console left in a background tab must stay truthful
  });
  return query.data;
}

// attempt fetches once and folds the result into the previous outcome. It
// never throws: a failure is part of the outcome, alongside the last values.
async function attempt(
  client: QueryClient,
  timeoutMs: number,
  signal: AbortSignal,
): Promise<LatestOutcome> {
  const previous = client.getQueryData<LatestOutcome>(latestKey);
  try {
    const measurements = await fetchLatestMeasurements(timeoutMs, signal);
    return { measurements, problem: undefined, answeredAt: new Date() };
  } catch (error) {
    return {
      measurements: previous?.measurements,
      problem: asError(error),
      answeredAt: previous?.answeredAt,
    };
  }
}

function asError(value: unknown): Error {
  return value instanceof Error ? value : new Error(String(value));
}
