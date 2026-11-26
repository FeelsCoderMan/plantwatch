import { useState } from "react";
import { messageFor } from "@/api/errorMessages";
import type { Measurement } from "@/api/schema";
import { inDisplayOrder, quantityLabel } from "@/features/measurements/quantities";
import { formatClock, formatValue } from "@/lib/format";
import { isStale, newestMeasuredAt } from "@/live/stale";
import { useNow } from "@/hooks/useNow";
import { useLive } from "@/live/LiveProvider/LiveProvider";
import { TREND_WINDOW_MS } from "@/live/constants";
import { Trend } from "@/features/measurements/Trend/Trend";
import { pointsBySeries, type TrendPoint } from "@/features/measurements/points";
import { seriesKey } from "@/live/measurements";
import { trendWindow, type TrendWindow } from "@/features/measurements/window";
import {
  TimeOverview,
  type OverviewSeries,
} from "@/features/measurements/TimeOverview/TimeOverview";
import { hasLeft, select, shownWindow, type Selection } from "@/features/measurements/timeRange";
import { MIN_SELECTION_MS } from "@/features/measurements/constants";
import styles from "@/features/measurements/MeasurementsPanel/MeasurementsPanel.module.css";

type Props = {
  refreshIntervalMs: number; // how often age-based labels (Stale) are re-checked
  staleAfterMs: number;
};

// MeasurementsPanel shows the newest value of every Quantity the Devices
// report, each with its Trend, as pushed live by the backend. The overview
// above them chooses the time range the Trends show (live by default).
export function MeasurementsPanel({ refreshIntervalMs, staleAfterMs }: Props) {
  const live = useLive();
  const now = useNow(refreshIntervalMs);
  const window = trendWindow(now, TREND_WINDOW_MS, staleAfterMs);
  const [selection, setSelection] = useState<Selection>(undefined);
  if (isLoading(live.latest, live.problem)) {
    return <p className={styles.note}>Loading measurements</p>;
  }
  if (isLeftBehind(selection, window)) {
    setSelection(undefined); // the window has slid past it: back to live
  }
  const shown = shownWindow(window, selection);
  const wholeWindow = pointsBySeries(live.recent, window.start);
  const trends = pointsBySeries(
    selection ? upTo(live.recent, shown.end) : live.recent,
    shown.start,
  );
  const ordered = inDisplayOrder(live.latest ?? []);
  const lastKnown = live.latest ?? [];
  const failed = live.problem !== undefined;
  return (
    <section aria-label="Latest measurements" className={styles.panel}>
      {live.problem && <ProblemBanner error={live.problem} lastKnown={lastKnown} />}
      {isWaitingForFirst(lastKnown, failed) && (
        <p className={styles.note}>Waiting for the first measurement from the sensor.</p>
      )}
      {hasAny(ordered) && (
        <TimeOverview
          series={overviewSeries(ordered, wholeWindow)}
          window={window}
          selection={selection}
          onChange={setSelection}
        />
      )}
      {ordered.map((m) => (
        <InstrumentFace
          key={seriesKey(m)}
          measurement={m}
          stale={isStale(m, now, staleAfterMs, live.devices)}
          trend={trends.get(seriesKey(m)) ?? []}
          window={shown}
          historyProblem={live.historyProblem}
          onSelect={(from, to) => {
            setSelection(select(window, from, to, MIN_SELECTION_MS));
          }}
          onBackToLive={() => {
            setSelection(undefined);
          }}
        />
      ))}
    </section>
  );
}

// isLoading reports whether nothing is known yet, not even a failure.
function isLoading(latest: Measurement[] | undefined, problem: Error | undefined): boolean {
  return latest === undefined && problem === undefined;
}

// isWaitingForFirst reports whether the backend is fine but has nothing yet.
function isWaitingForFirst(lastKnown: Measurement[], failed: boolean): boolean {
  return !failed && lastKnown.length === 0;
}

// ProblemBanner says what went wrong and, if values are still shown, how old they are.
function ProblemBanner({ error, lastKnown }: { error: Error; lastKnown: Measurement[] }) {
  const newest = newestMeasuredAt(lastKnown);
  return (
    <p role="alert" className={styles.problem}>
      {messageFor(error)}
      {newest && ` Showing values from ${formatClock(newest)}.`}
    </p>
  );
}

type FaceProps = {
  measurement: Measurement;
  stale: boolean;
  trend: TrendPoint[];
  window: TrendWindow;
  historyProblem: Error | undefined;
  onSelect: (from: Date, to: Date) => void;
  onBackToLive: () => void;
};

function InstrumentFace({
  measurement,
  stale,
  trend,
  window,
  historyProblem,
  onSelect,
  onBackToLive,
}: FaceProps) {
  return (
    <article data-state={stale ? "stale" : "normal"} className={styles.face}>
      <h2 className={styles.label}>{quantityLabel(measurement.quantity)}</h2>
      <p className={styles.reading}>
        <span className={styles.value}>{formatValue(measurement.value)}</span>
        <span className={styles.unit}>{measurement.unit}</span>
      </p>
      <p className={styles.time}>
        Measured {formatClock(measurement.measuredAt)}
        {stale && <span className={styles.staleTag}>Stale</span>}
      </p>
      <Trend
        label={quantityLabel(measurement.quantity)}
        unit={measurement.unit}
        points={trend}
        window={window}
        stoppedAt={stale ? measurement.measuredAt : undefined}
        historyProblem={historyProblem}
        onSelect={onSelect}
        onBackToLive={onBackToLive}
      />
    </article>
  );
}

// upTo keeps the Measurements up to end: a paused range shows nothing after it.
function upTo(measurements: Measurement[], end: Date): Measurement[] {
  return measurements.filter((m) => m.measuredAt <= end);
}

// hasAny reports whether there is at least one Measurement to show.
function hasAny(measurements: Measurement[]): boolean {
  return measurements.length > 0;
}

// overviewSeries is each Quantity's points over the whole window, for the overview.
function overviewSeries(
  measurements: Measurement[],
  points: Map<string, TrendPoint[]>,
): OverviewSeries[] {
  return measurements.map((m) => ({
    label: quantityLabel(m.quantity),
    points: points.get(seriesKey(m)) ?? [],
  }));
}

// isLeftBehind reports whether there is a selection the window has slid past.
function isLeftBehind(selection: Selection, window: TrendWindow): boolean {
  return selection !== undefined && hasLeft(selection, window);
}
