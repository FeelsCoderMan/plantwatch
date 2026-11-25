import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { fetchMeasurementHistory } from "@/api/measurements";
import type { Measurement } from "@/api/schema";
import type { LatestOutcome } from "@/features/measurements/useLatestMeasurements";
import { pointsBySeries, uniqueSince, type TrendPoint } from "@/features/trends/points";
import type { TrendWindow } from "@/features/trends/window";

// TrendData is every Trend's points (by series key) and, if the history
// back-fill failed, why.
export type TrendData = {
  series: Map<string, TrendPoint[]>;
  historyProblem: Error | undefined;
};

// useTrendPoints back-fills each Trend from history once, at mount, then
// appends every newly polled Measurement, all within the window.
export function useTrendPoints(
  outcome: LatestOutcome | undefined,
  window: TrendWindow,
  requestTimeoutMs: number,
): TrendData {
  const [backFill] = useState(() => ({ from: window.start, to: window.end }));
  const history = useQuery({
    queryKey: ["measurements", "history", backFill.from.toISOString()],
    queryFn: ({ signal }) =>
      fetchMeasurementHistory(backFill.from, backFill.to, requestTimeoutMs, signal),
    staleTime: Infinity,
  });
  const polled = usePolledMeasurements(outcome, window.start);
  return {
    series: pointsBySeries([...(history.data ?? []), ...polled], window.start),
    historyProblem: history.error ?? undefined,
  };
}

// usePolledMeasurements keeps the Measurements of every successful poll that
// still fall inside the window, each once: memory stays bounded however long
// the console runs. It updates during render when a new answer arrives
// (React's "adjust state on prop change" pattern), so no effect is needed.
function usePolledMeasurements(
  outcome: LatestOutcome | undefined,
  windowStart: Date,
): Measurement[] {
  const [seen, setSeen] = useState<Date | undefined>(undefined);
  const [polled, setPolled] = useState<Measurement[]>([]);
  const answeredAt = outcome?.answeredAt;
  if (isNewAnswer(answeredAt, seen)) {
    setSeen(answeredAt);
    setPolled(uniqueSince([...polled, ...(outcome?.measurements ?? [])], windowStart));
  }
  return polled;
}

// isNewAnswer reports whether the backend has answered since we last looked.
function isNewAnswer(answeredAt: Date | undefined, seen: Date | undefined): answeredAt is Date {
  return answeredAt !== undefined && answeredAt !== seen;
}
