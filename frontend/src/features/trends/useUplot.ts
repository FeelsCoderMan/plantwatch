import { useEffect, useRef, useState } from "react";
import uPlot from "uplot";
import { TREND_HEIGHT_PX, TREND_MIN_WIDTH_PX, TREND_Y_TICK_SPACE_PX } from "@/constants";
import { formatClock, formatValue } from "@/features/measurements/format";
import { HH_MM_LENGTH } from "@/features/trends/constants";

// Readout is what the crosshair points at: a value and when it was measured.
export type Readout = { value: string; at: string };

// useUplot draws data with uPlot into the returned container, keeps the
// x-axis on [xMin, xMax], redraws when data changes (no animation), and
// reports what the crosshair points at. step(±1) moves the crosshair by one
// point, for keyboard use.
export function useUplot(data: uPlot.AlignedData, xMin: number, xMax: number, unit: string) {
  const container = useRef<HTMLDivElement>(null);
  const plot = useRef<uPlot | null>(null);
  const [readout, setReadout] = useState<Readout | undefined>(undefined);

  useEffect(() => {
    const host = container.current;
    if (!host) {
      return;
    }
    const chart = new uPlot(trendOptions(widthOf(host), unit, setReadout), data, host);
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
    // Created once per unit; data and window updates go through setData/setScale below.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [unit]);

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
      clearCursor(plot.current);
    },
  };
}

// stepCursor moves the crosshair by `by` points, starting from the newest.
function stepCursor(chart: uPlot | null, by: number) {
  const xs = chart?.data[0];
  if (!chart || !hasPoints(xs)) {
    return;
  }
  const from = chart.cursor.idx ?? xs.length;
  const idx = Math.min(Math.max(from + by, 0), xs.length - 1);
  const x = xs[idx];
  if (x !== undefined) {
    chart.setCursor({ left: chart.valToPos(x, "x"), top: chart.over.clientHeight / 2 });
  }
}

// hasPoints reports whether the plot has any x values to step through.
function hasPoints(xs: uPlot.AlignedData[0] | undefined): xs is uPlot.AlignedData[0] {
  return xs !== undefined && xs.length > 0;
}

function clearCursor(chart: uPlot | null) {
  chart?.setCursor({ left: -10, top: -10 });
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
): uPlot.Options {
  const ink = token("--ink");
  const graphite = token("--graphite");
  const grid = token("--grid");
  const font = `12px ${token("--font")}`;
  return {
    width,
    height: TREND_HEIGHT_PX,
    legend: { show: false },
    cursor: { y: false, points: { show: true, size: 6, fill: ink } },
    scales: { x: { time: true } },
    series: [{}, { stroke: ink, width: 2, spanGaps: false, points: { show: false } }],
    axes: [
      {
        stroke: graphite,
        font,
        grid: { show: false },
        ticks: { show: false },
        values: (_u, splits) => splits.map((s) => hoursMinutes(s)),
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
          onReadout(readoutAt(u, u.cursor.idx, unit));
        },
      ],
    },
  };
}

// readoutAt describes the point at idx, or nothing when the cursor is off the plot.
function readoutAt(u: uPlot, idx: number | null | undefined, unit: string): Readout | undefined {
  if (idx === null || idx === undefined) {
    return undefined;
  }
  const x = u.data[0][idx];
  const y = u.data[1]?.[idx];
  if (x === undefined || y === undefined || y === null) {
    return undefined;
  }
  return { value: `${formatValue(y)} ${unit}`, at: formatClock(new Date(x * 1_000)) };
}

function token(name: string): string {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim();
}

// hoursMinutes labels the time axis in 24-hour HH:MM, like the rest of the console.
function hoursMinutes(seconds: number): string {
  return formatClock(new Date(seconds * 1_000)).slice(0, HH_MM_LENGTH);
}
