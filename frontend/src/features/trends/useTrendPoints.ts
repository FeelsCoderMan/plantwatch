import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { fetchMeasurementHistory } from "@/api/measurements";
import type { Measurement } from "@/api/schema";
import { pointsByQuantity, type TrendPoint } from "@/features/trends/points";
import type { LatestOutcome } from "@/features/measurements/useLatestMeasurements";

// useTrendPoints back-fills each Trend from history once, at mount, then
// appends every newly polled Measurement. Returns one oldest-first series per
// Quantity, trimmed to [now - windowMs, now].
export function useTrendPoints(
  outcome: LatestOutcome | undefined,
  now: Date,
  windowMs: number,
  requestTimeoutMs: number,
): Map<string, TrendPoint[]> {
  const [mountedAt] = useState(() => new Date());
  const history = useQuery({
    queryKey: ["measurements", "history", mountedAt.toISOString()],
    queryFn: ({ signal }) =>
      fetchMeasurementHistory(
        new Date(mountedAt.getTime() - windowMs),
        mountedAt,
        requestTimeoutMs,
        signal,
      ),
    staleTime: Infinity,
  });
  const polled = usePolledMeasurements(outcome);
  return pointsByQuantity([...(history.data ?? []), ...polled], new Date(now.getTime() - windowMs));
}

// usePolledMeasurements accumulates the Measurements of every successful
// poll. It updates during render when a new answer arrives (React's
// "adjust state on prop change" pattern), so no effect is needed.
function usePolledMeasurements(outcome: LatestOutcome | undefined): Measurement[] {
  const [seen, setSeen] = useState<Date | undefined>(undefined);
  const [polled, setPolled] = useState<Measurement[]>([]);
  const answeredAt = outcome?.answeredAt;
  if (answeredAt && answeredAt !== seen) {
    setSeen(answeredAt);
    setPolled([...polled, ...(outcome.measurements ?? [])]);
  }
  return polled;
}
