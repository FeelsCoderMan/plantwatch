import { useEffect, useRef, useState } from "react";
import uPlot from "uplot";
import { formatClock, formatValue } from "@/lib/format";
import {
  CURSOR_POINT_SIZE_PX,
  HH_MM_LENGTH,
  MIN_DRAG_PX,
  SECONDS_LABELS_BELOW_S,
  OFFSCREEN_CURSOR_PX,
  TREND_HEIGHT_PX,
  TREND_MIN_WIDTH_PX,
  TREND_Y_TICK_SPACE_PX,
} from "@/features/measurements/constants";
import type { TrendWindow } from "@/features/measurements/window";
import { useTheme } from "@/components/ThemeProvider/ThemeProvider";
import { fromSeconds, toSeconds } from "@/lib/time";

// Readout is what the crosshair points at: a value and when it was measured.
export type Readout = { value: string; at: string };

// useUplot draws data with uPlot into the returned container, keeps the
// x-axis on the window, redraws when data changes (no animation), and reports
// what the crosshair points at. step(±1) moves the crosshair to the previous
// or next real point (skipping line breaks), for keyboard use.
export function useUplot(
  data: uPlot.AlignedData,
  window: TrendWindow,
  unit: string,
  onSelect: (from: Date, to: Date) => void, // a drag across the plot
) {
  const container = useRef<HTMLDivElement>(null);
  const latestOnSelect = useRef(onSelect);
  useEffect(() => {
    latestOnSelect.current = onSelect; // the latest handler, without recreating the chart
  });
  const plot = useRef<uPlot | null>(null);
  const [readout, setReadout] = useState<Readout | undefined>(undefined);
  const { theme } = useTheme(); // a canvas keeps its colours: redraw on a theme change
  const xMin = toSeconds(window.start);
  const xMax = toSeconds(window.end);

  useEffect(() => {
    const host = container.current;
    if (!host) {
      return;
    }
    const chart = new uPlot(
      trendOptions(widthOf(host), unit, setReadout, (from, to) => {
        latestOnSelect.current(from, to);
      }),
      data,
      host,
    );
    chart.setScale("x", { min: xMin, max: xMax });
    plot.current = chart;
    const resize = new ResizeObserver(() => {
      chart.setSize({ width: widthOf(host), height: TREND_HEIGHT_PX });
    });
    resize.observe(host);
    return () => {
      resize.disconnect();
      chart.destroy();
      plot.current = null;
    };
    // Created once per unit and theme; data and window updates go through setData/setScale below.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [unit, theme]);

  useEffect(() => {
    const chart = plot.current;
    if (!chart) {
      return;
    }
    chart.setData(data, false);
    chart.setScale("x", { min: xMin, max: xMax });
  }, [data, xMin, xMax]);

  return {
    container,
    readout,
    step: (by: number) => {
      stepCursor(plot.current, by);
    },
    clear: () => {
      hideCursor(plot.current);
    },
  };
}

// stepCursor moves the crosshair by `by` real points, starting from the newest.
function stepCursor(chart: uPlot | null, by: number) {
  if (!chart) {
    return;
  }
  const target = readableIndexFrom(chart.data, chart.cursor.idx ?? undefined, by);
  const x = target === undefined ? undefined : pointAt(chart.data, target)?.x;
  if (x !== undefined) {
    chart.setCursor({ left: chart.valToPos(x, "x"), top: chart.over.clientHeight / 2 });
  }
}

// readableIndexFrom walks `by` steps from `from` (or from past the end when
// the crosshair is idle), skipping line breaks, and returns the index it lands
// on, or undefined when it walks off the data.
function readableIndexFrom(
  data: uPlot.AlignedData,
  from: number | undefined,
  by: number,
): number | undefined {
  const count = pointCount(data);
  let idx = from ?? count;
  for (let moved = 0; moved < Math.abs(by); moved++) {
    idx = nextReadable(data, idx, Math.sign(by));
    if (idx < 0 || idx >= count) {
      return undefined;
    }
  }
  return idx;
}

// nextReadable is the nearest index past idx in direction dir that has a value.
function nextReadable(data: uPlot.AlignedData, idx: number, dir: number): number {
  let next = idx + dir;
  while (isLineBreak(data, next)) {
    next += dir;
  }
  return next;
}

// isLineBreak reports whether idx is one of the nulls that break the line.
function isLineBreak(data: uPlot.AlignedData, idx: number): boolean {
  const point = pointAt(data, idx);
  return point !== undefined && point.y === null;
}

// pointAt returns the x/y pair at idx, or undefined outside the data.
function pointAt(
  data: uPlot.AlignedData,
  idx: number,
): { x: number; y: number | null | undefined } | undefined {
  const x = data[0][idx];
  return x === undefined ? undefined : { x, y: data[1]?.[idx] };
}

// pointCount is how many x values the plot has.
function pointCount(data: uPlot.AlignedData): number {
  return data[0].length;
}

function hideCursor(chart: uPlot | null) {
  chart?.setCursor({ left: OFFSCREEN_CURSOR_PX, top: OFFSCREEN_CURSOR_PX });
}

function widthOf(host: HTMLElement): number {
  return Math.max(host.clientWidth, TREND_MIN_WIDTH_PX);
}

// trendOptions styles the plot from the design tokens (a canvas can't read
// CSS variables, so their values are looked up once here).
function trendOptions(
  width: number,
  unit: string,
  onReadout: (r: Readout | undefined) => void,
  onSelect: (from: Date, to: Date) => void,
): uPlot.Options {
  const ink = token("--ink");
  const graphite = token("--graphite");
  const grid = token("--grid");
  const font = `${token("--size-axis")} ${token("--font")}`;
  return {
    width,
    height: TREND_HEIGHT_PX,
    legend: { show: false },
    cursor: {
      y: false,
      points: { show: true, size: CURSOR_POINT_SIZE_PX, fill: ink },
      // A drag selects a time range (the overview narrows to it); uPlot
      // itself never zooms, and double-click is the overview's (back to live).
      drag: { x: true, y: false, setScale: false },
      bind: { dblclick: () => () => null },
    },
    scales: { x: { time: true } },
    series: [{}, { stroke: ink, width: 2, spanGaps: false, points: { show: false } }],
    axes: [
      {
        stroke: graphite,
        font,
        grid: { show: false },
        ticks: { show: false },
        values: (u, splits) => splits.map((s) => axisClock(s, spanOf(u))),
      },
      {
        stroke: graphite,
        font,
        grid: { stroke: grid, width: 1 },
        ticks: { show: false },
        space: TREND_Y_TICK_SPACE_PX,
      },
    ],
    hooks: {
      setCursor: [
        (u) => {
          onReadout(readoutAt(u.data, u.cursor.idx, unit));
        },
      ],
      setSelect: [
        (u) => {
          if (u.select.width >= MIN_DRAG_PX) {
            const left = u.posToVal(u.select.left, "x");
            const right = u.posToVal(u.select.left + u.select.width, "x");
            onSelect(fromSeconds(left), fromSeconds(right));
          }
          u.setSelect({ left: 0, top: 0, width: 0, height: 0 }, false); // the overview shows the range
        },
      ],
    },
  };
}

// readoutAt describes the point at idx, or nothing when the cursor is off the
// plot or on a line break.
function readoutAt(
  data: uPlot.AlignedData,
  idx: number | null | undefined,
  unit: string,
): Readout | undefined {
  const point = idx === null || idx === undefined ? undefined : pointAt(data, idx);
  if (point?.y === null || point?.y === undefined) {
    return undefined;
  }
  return { value: `${formatValue(point.y)} ${unit}`, at: formatClock(fromSeconds(point.x)) };
}

function token(name: string): string {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim();
}

// axisClock labels the time axis in 24-hour HH:MM, like the rest of the
// console, or HH:MM:SS when the Trend shows only a few minutes.
function axisClock(seconds: number, span: number): string {
  const clock = formatClock(fromSeconds(seconds));
  return span < SECONDS_LABELS_BELOW_S ? clock : clock.slice(0, HH_MM_LENGTH);
}

// spanOf is how many seconds the plot's x-axis shows.
function spanOf(u: uPlot): number {
  const { min, max } = u.scales.x ?? {};
  return min === undefined || max === undefined ? Infinity : max - min;
}
