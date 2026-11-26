import { describe, expect, it } from "vitest";
import {
  hasLeft,
  moveSelection,
  resizeSelection,
  select,
  shownWindow,
  type TimeRange,
} from "@/features/measurements/timeRange";
import { trendWindow } from "@/features/measurements/window";

// The time range chosen on the overview, like DevTools' Network overview:
// dragging selects, edges resize, the middle moves; everything stays inside
// the window; a selection holds still while live values arrive.
const at = (s: number) => new Date(Date.UTC(2026, 10, 26, 12, 0, s));
const window = trendWindow(at(600), 600_000, 3_000); // 12:00:00 → 12:10:00
const MIN = 10_000;
const range = (a: number, b: number): TimeRange => ({ from: at(a), to: at(b) });

describe("select", () => {
  it.each([
    { name: "dragging right selects from where it started", a: 100, b: 200, want: range(100, 200) },
    { name: "dragging left selects the same range", a: 200, b: 100, want: range(100, 200) },
    {
      name: "a drag past the window's edges is clamped to them",
      a: -50,
      b: 700,
      want: range(0, 600),
    },
    { name: "a click without a drag selects nothing", a: 300, b: 300, want: undefined },
    {
      name: "a drag shorter than the minimum selects the minimum",
      a: 300,
      b: 303,
      want: range(300, 310),
    },
    {
      name: "the minimum near the window's end stays inside it",
      a: 598,
      b: 600,
      want: range(590, 600),
    },
  ])("$name", ({ a, b, want }) => {
    expect(select(window, at(a), at(b), MIN)).toEqual(want);
  });
});

describe("resizeSelection", () => {
  it.each([
    { name: "the left edge moves", edge: "from" as const, to: 50, want: range(50, 200) },
    { name: "the right edge moves", edge: "to" as const, to: 400, want: range(100, 400) },
    {
      name: "an edge dragged past the other swaps them",
      edge: "from" as const,
      to: 300,
      want: range(200, 300),
    },
    { name: "an edge stops at the window", edge: "to" as const, to: 900, want: range(100, 600) },
    {
      name: "an edge can't make it shorter than the minimum",
      edge: "to" as const,
      to: 102,
      want: range(100, 110),
    },
  ])("$name", ({ edge, to, want }) => {
    expect(resizeSelection(range(100, 200), edge, at(to), window, MIN)).toEqual(want);
  });
});

describe("moveSelection", () => {
  it.each([
    { name: "the selection moves as a whole", by: 50_000, want: range(150, 250) },
    {
      name: "it stops at the window's start, keeping its length",
      by: -500_000,
      want: range(0, 100),
    },
    {
      name: "it stops at the window's end, keeping its length",
      by: 900_000,
      want: range(500, 600),
    },
  ])("$name", ({ by, want }) => {
    expect(moveSelection(range(100, 200), by, window)).toEqual(want);
  });
});

describe("shownWindow", () => {
  it.each([
    { name: "live: the whole window", selection: undefined, now: 600, want: [0, 600] },
    {
      name: "a selection: just that range",
      selection: range(100, 200),
      now: 600,
      want: [100, 200],
    },
    {
      name: "a live point arriving doesn't move a selection",
      selection: range(100, 200),
      now: 650,
      want: [100, 200],
    },
    {
      name: "a range the window has partly slid past stays whole, as its label says",
      selection: range(100, 200),
      now: 750,
      want: [100, 200],
    },
    {
      name: "a selection the window has left entirely goes back to live",
      selection: range(100, 200),
      now: 900,
      want: [300, 900],
    },
  ])("$name", ({ selection, now, want }) => {
    const live = trendWindow(at(now), 600_000, 3_000);
    const shown = shownWindow(live, selection);
    expect([shown.start, shown.end]).toEqual(want.map(at));
    expect(shown.maxStepMs).toBe(3_000);
  });
});

describe("hasLeft", () => {
  it.each([
    { name: "a range inside the window hasn't left it", now: 600, want: false },
    { name: "a range the window has partly slid past hasn't left it", now: 750, want: false },
    { name: "a range wholly before the window has left it", now: 900, want: true },
  ])("$name", ({ now, want }) => {
    expect(hasLeft(range(100, 200), trendWindow(at(now), 600_000, 3_000))).toBe(want);
  });
});
