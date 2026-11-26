import { useRef, type KeyboardEvent, type PointerEvent } from "react";
import {
  KEY_SELECTION_MS,
  MIN_SELECTION_MS,
  OVERVIEW_HEIGHT,
  OVERVIEW_INSET,
  OVERVIEW_WIDTH,
  RANGE_TEXT,
  SELECTION_STEP_MS,
} from "@/features/measurements/constants";
import { gapsIn, type TrendPoint } from "@/features/measurements/points";
import {
  moveSelection,
  resizeSelection,
  select,
  type Edge,
  type Selection,
  type TimeRange,
} from "@/features/measurements/timeRange";
import type { TrendWindow } from "@/features/measurements/window";
import { formatClock } from "@/lib/format";
import styles from "@/features/measurements/TimeOverview/TimeOverview.module.css";

// OverviewSeries is one Quantity drawn on the overview.
export type OverviewSeries = { label: string; points: TrendPoint[] };

type Props = {
  series: OverviewSeries[];
  window: TrendWindow; // the whole live window the strip spans
  selection: Selection;
  onChange: (s: Selection) => void;
};

// Drag is what a pointer drag on the strip is doing.
type Drag =
  | { kind: "create"; origin: Date }
  | { kind: "move"; origin: Date; start: TimeRange }
  | { kind: "resize"; edge: Edge; start: TimeRange };

const EDGES: readonly Edge[] = ["from", "to"];

// TimeOverview is the time-range overview over both Trends, like the overview
// in a browser's network panel: the whole window as a strip, where a drag
// selects a range (its edges resize it, its middle moves it) and the Trends
// show just that range, paused, until "Back to live" or a double-click.
// ← / → on the strip select the last minute, or move the selection; on an
// edge, they resize it.
export function TimeOverview({ series, window, selection, onChange }: Props) {
  const strip = useRef<HTMLDivElement>(null);
  const drag = useRef<Drag | null>(null);

  // timeAt is the moment under a pointer's x on the strip.
  function timeAt(clientX: number): Date {
    const rect = strip.current?.getBoundingClientRect();
    const fraction = hasWidth(rect) ? (clientX - rect.left) / rect.width : 0;
    return momentAt(window, fraction);
  }

  function onPointerDown(e: PointerEvent<HTMLDivElement>) {
    drag.current = dragFrom(timeAt(e.clientX), (e.target as HTMLElement).dataset.edge, selection);
    e.currentTarget.setPointerCapture(e.pointerId);
  }

  function onPointerMove(e: PointerEvent<HTMLDivElement>) {
    const d = drag.current;
    if (d) {
      const next = dragged(d, timeAt(e.clientX), window);
      if (next) {
        onChange(next);
      }
    }
  }

  function onPointerUp() {
    drag.current = null;
  }

  function onEdgeKey(e: KeyboardEvent, edge: Edge) {
    const by = keyStep(e.key);
    if (!selection) {
      return; // nothing selected to resize
    }
    if (by === 0) {
      return; // not an arrow
    }
    e.preventDefault();
    const moved = new Date(selection[edge].getTime() + by);
    onChange(resizeSelection(selection, edge, moved, window, MIN_SELECTION_MS));
  }

  function onStripKey(e: KeyboardEvent) {
    const by = keyStep(e.key);
    if (isStripStep(by, e)) {
      e.preventDefault();
      onChange(selection ? moveSelection(selection, by, window) : lastMinute(window));
    }
  }

  return (
    <section aria-label={RANGE_TEXT.heading} className={styles.overview}>
      <div className={styles.head}>
        <p className={styles.state} aria-live="polite" data-paused={selection ? true : undefined}>
          {selection
            ? RANGE_TEXT.paused(formatClock(selection.from), formatClock(selection.to))
            : RANGE_TEXT.live(window.minutes)}
        </p>
        {selection && (
          <button
            type="button"
            className={styles.live}
            onClick={() => {
              onChange(undefined);
            }}
          >
            {RANGE_TEXT.backToLive}
          </button>
        )}
      </div>
      <div
        ref={strip}
        className={styles.strip}
        tabIndex={0}
        role="group"
        aria-label={`${RANGE_TEXT.heading}. ${RANGE_TEXT.help}`}
        onPointerDown={onPointerDown}
        onPointerMove={onPointerMove}
        onPointerUp={onPointerUp}
        onPointerCancel={onPointerUp}
        onDoubleClick={() => {
          onChange(undefined);
        }}
        onKeyDown={onStripKey}
      >
        <svg
          className={styles.lines}
          viewBox={`0 0 ${String(OVERVIEW_WIDTH)} ${String(OVERVIEW_HEIGHT)}`}
          preserveAspectRatio="none"
          aria-hidden="true"
        >
          {series.map((s, i) => (
            <path key={s.label} d={linePath(s.points, window)} data-series={i} />
          ))}
        </svg>
        {selection && (
          <div className={styles.selection} style={placement(selection, window)}>
            {EDGES.map((edge) => (
              <span
                key={edge}
                data-edge={edge}
                className={styles.edge}
                role="slider"
                tabIndex={0}
                aria-label={edge === "from" ? RANGE_TEXT.start : RANGE_TEXT.end}
                aria-valuemin={window.start.getTime()}
                aria-valuemax={window.end.getTime()}
                aria-valuenow={selection[edge].getTime()}
                aria-valuetext={formatClock(selection[edge])}
                onKeyDown={(e) => {
                  onEdgeKey(e, edge);
                }}
              />
            ))}
          </div>
        )}
      </div>
      <p className={styles.key}>
        {series.map((s, i) => (
          <span key={s.label} className={styles.keyItem} data-series={i}>
            {s.label}
          </span>
        ))}
      </p>
    </section>
  );
}

// dragFrom decides what a drag starting at `at` does: an edge resizes the
// selection, its middle moves it, anywhere else starts a new one.
function dragFrom(at: Date, edge: string | undefined, selection: Selection): Drag {
  if (!selection) {
    return { kind: "create", origin: at };
  }
  if (isEdge(edge)) {
    return { kind: "resize", edge, start: selection };
  }
  if (isInside(at, selection)) {
    return { kind: "move", origin: at, start: selection };
  }
  return { kind: "create", origin: at };
}

// dragged is the selection a drag has made by reaching `at`; nothing for a
// new drag that hasn't moved yet.
function dragged(d: Drag, at: Date, window: TrendWindow): Selection {
  if (d.kind === "create") {
    return select(window, d.origin, at, MIN_SELECTION_MS);
  }
  if (d.kind === "move") {
    return moveSelection(d.start, at.getTime() - d.origin.getTime(), window);
  }
  return resizeSelection(d.start, d.edge, at, window, MIN_SELECTION_MS);
}

// lastMinute selects the window's newest minute.
function lastMinute(window: TrendWindow): Selection {
  return select(
    window,
    new Date(window.end.getTime() - KEY_SELECTION_MS),
    window.end,
    MIN_SELECTION_MS,
  );
}

// placement positions the selection on the strip, never past its ends.
function placement(r: TimeRange, window: TrendWindow): { left: string; width: string } {
  const left = Math.max(0, fractionOf(r.from, window));
  const right = Math.min(1, fractionOf(r.to, window));
  return { left: percent(left), width: percent(Math.max(0, right - left)) };
}

// spanOf is how long the window lasts, in ms.
function spanOf(window: TrendWindow): number {
  return window.end.getTime() - window.start.getTime();
}

// momentAt is the moment a fraction (0–1) of the way across the window.
function momentAt(window: TrendWindow, fraction: number): Date {
  const clamped = Math.min(1, Math.max(0, fraction));
  return new Date(window.start.getTime() + clamped * spanOf(window));
}

// fractionOf is how far t lies across the window, 0–1.
function fractionOf(t: Date, window: TrendWindow): number {
  const span = spanOf(window);
  return span > 0 ? (t.getTime() - window.start.getTime()) / span : 0;
}

function percent(x: number): string {
  return `${String(x * 100)}%`;
}

// hasWidth reports whether the strip has been laid out.
function hasWidth(rect: DOMRect | undefined): rect is DOMRect {
  return rect !== undefined && rect.width > 0;
}

// isEdge reports whether a pointer went down on one of the selection's edges.
function isEdge(value: string | undefined): value is Edge {
  return value === "from" || value === "to";
}

// isInside reports whether t falls within r.
function isInside(t: Date, r: TimeRange): boolean {
  return t >= r.from && t <= r.to;
}

// isStripStep reports whether a key press is an arrow aimed at the strip
// itself (not at one of the selection's edges, which handle their own).
function isStripStep(by: number, e: KeyboardEvent): boolean {
  return by !== 0 && e.target === e.currentTarget;
}

// startsLine reports whether a point begins a stretch of line: the first
// point, or the first after a gap.
function startsLine(index: number, p: TrendPoint, breaks: Set<number>): boolean {
  return index === 0 || breaks.has(p.at.getTime());
}

// keyStep maps ← / → to a step back or forward; other keys do nothing.
function keyStep(key: string): number {
  if (key === "ArrowLeft") {
    return -SELECTION_STEP_MS;
  }
  return key === "ArrowRight" ? SELECTION_STEP_MS : 0;
}

// linePath draws points across the strip (x by time, y scaled to the
// series' own range, so both Quantities fit), breaking at gaps.
function linePath(points: TrendPoint[], window: TrendWindow): string {
  const values = points.map((p) => p.value);
  const low = Math.min(...values);
  const high = Math.max(...values);
  const usable = OVERVIEW_HEIGHT - 2 * OVERVIEW_INSET;
  const breaks = new Set(gapsIn(points, window.maxStepMs).map((g) => g.to.getTime()));
  return points
    .map((p, i) => {
      const x = (fractionOf(p.at, window) * OVERVIEW_WIDTH).toFixed(1);
      const level = high > low ? (p.value - low) / (high - low) : 0.5;
      const y = (OVERVIEW_HEIGHT - OVERVIEW_INSET - level * usable).toFixed(1);
      return `${startsLine(i, p, breaks) ? "M" : "L"}${x},${y}`;
    })
    .join("");
}
