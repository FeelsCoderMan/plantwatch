import { MS_PER_MINUTE } from "@/lib/constants";
import type { TrendWindow } from "@/features/measurements/window";

// TimeRange is a stretch of time chosen on the overview.
export type TimeRange = { from: Date; to: Date };

// Selection is the chosen range, or undefined for live: the Trends follow the
// whole window as values arrive.
export type Selection = TimeRange | undefined;

// Edge is one end of a range.
export type Edge = "from" | "to";

// select is the range dragged from a to b, in either direction, clamped to
// the window; a click without a drag selects nothing, and a shorter drag
// selects the minimum.
export function select(window: TrendWindow, a: Date, b: Date, minMs: number): Selection {
  if (isSameMoment(a, b)) {
    return undefined;
  }
  const [from, to] = ordered(clampTo(a, window), clampTo(b, window));
  return atLeast({ from, to }, window, minMs, "to");
}

// resizeSelection moves one edge of r to at (an edge dragged past the other
// swaps them), clamped to the window and never shorter than the minimum; the
// dragged edge is the one that grows.
export function resizeSelection(
  r: TimeRange,
  edge: Edge,
  at: Date,
  window: TrendWindow,
  minMs: number,
): TimeRange {
  const fixed = edge === "from" ? r.to : r.from;
  const [from, to] = ordered(fixed, clampTo(at, window));
  return atLeast({ from, to }, window, minMs, edge);
}

// moveSelection shifts r by byMs, stopping at the window's ends with its length kept.
export function moveSelection(r: TimeRange, byMs: number, window: TrendWindow): TimeRange {
  const length = lengthOf(r);
  const from = within(
    r.from.getTime() + byMs,
    window.start.getTime(),
    window.end.getTime() - length,
  );
  return { from: new Date(from), to: new Date(from + length) };
}

// hasLeft reports whether the window has slid wholly past r: nothing in it is
// kept any more, so the Trends go back to live.
export function hasLeft(r: TimeRange, live: TrendWindow): boolean {
  return r.to <= live.start;
}

// shownWindow is what the Trends show: the live window, or the selected range,
// whole (as the overview labels it), held still while live values arrive.
export function shownWindow(live: TrendWindow, s: Selection): TrendWindow {
  if (isLive(s, live)) {
    return live;
  }
  return {
    start: s.from,
    end: s.to,
    minutes: Math.max(1, Math.round(lengthOf(s) / MS_PER_MINUTE)),
    maxStepMs: live.maxStepMs,
  };
}

// isLive reports whether the Trends follow the live window: nothing is
// selected, or the window has left the selection.
function isLive(s: Selection, live: TrendWindow): s is undefined {
  return s === undefined || hasLeft(s, live);
}

// isSameMoment reports whether a and b are the same instant (a click, not a drag).
function isSameMoment(a: Date, b: Date): boolean {
  return a.getTime() === b.getTime();
}

// lengthOf is how long r lasts, in ms.
function lengthOf(r: TimeRange): number {
  return r.to.getTime() - r.from.getTime();
}

// within keeps n between low and high.
function within(n: number, low: number, high: number): number {
  return Math.min(Math.max(n, low), high);
}

// clampTo keeps t inside the window.
function clampTo(t: Date, window: TrendWindow): Date {
  return new Date(within(t.getTime(), window.start.getTime(), window.end.getTime()));
}

// ordered puts two moments in time order.
function ordered(a: Date, b: Date): [Date, Date] {
  return a <= b ? [a, b] : [b, a];
}

// atLeast widens r to the minimum length by moving its `grow` edge away from
// the other, staying inside the window.
function atLeast(r: TimeRange, window: TrendWindow, minMs: number, grow: Edge): TimeRange {
  if (lengthOf(r) >= minMs) {
    return r;
  }
  const wanted = grow === "to" ? r.from.getTime() : r.to.getTime() - minMs;
  const start = within(wanted, window.start.getTime(), window.end.getTime() - minMs);
  return { from: new Date(start), to: new Date(start + minMs) };
}
