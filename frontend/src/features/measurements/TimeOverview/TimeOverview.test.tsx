import { fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { TimeOverview } from "@/features/measurements/TimeOverview/TimeOverview";
import type { Selection } from "@/features/measurements/timeRange";
import { trendWindow } from "@/features/measurements/window";

// The overview strip, as a person uses it: drag to select, drag the middle to
// move, drag an edge to resize, Back to live or a double-click to resume, and
// the same from the keyboard. jsdom lays nothing out, so the strip is given a
// 1000 px width (1 px = 600 ms of the 12:00–12:10 window) and pointer capture
// is stubbed.
const at = (s: number) => new Date(Date.UTC(2026, 10, 26, 12, 0, s));
const window = trendWindow(at(600), 600_000, 3_000);
const STRIP_PX = 1000;

function Harness({ start }: { start?: Selection }) {
  const [selection, setSelection] = useState<Selection>(start);
  return <TimeOverview series={[]} window={window} selection={selection} onChange={setSelection} />;
}

beforeEach(() => {
  vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockReturnValue(
    DOMRect.fromRect({ x: 0, y: 0, width: STRIP_PX, height: 56 }),
  );
  HTMLElement.prototype.setPointerCapture = () => undefined;
});

afterEach(() => {
  vi.restoreAllMocks();
  Reflect.deleteProperty(HTMLElement.prototype, "setPointerCapture");
});

function strip(): HTMLElement {
  return screen.getByRole("group", { name: /Time range/ });
}

// drag drags from x to x2 (px across the strip), starting on target.
function drag(target: HTMLElement, x: number, x2: number) {
  fireEvent.pointerDown(target, { clientX: x, pointerId: 1 });
  fireEvent.pointerMove(strip(), { clientX: x2, pointerId: 1 });
  fireEvent.pointerUp(strip(), { clientX: x2, pointerId: 1 });
}

const selected = { from: at(270), to: at(420) }; // 12:04:30 to 12:07:00

describe("TimeOverview", () => {
  it.each([
    {
      name: "dragging across the strip selects that range and pauses",
      start: undefined,
      act: () => {
        drag(strip(), 450, 700);
      },
      shows: "Paused: 12:04:30 to 12:07:00",
    },
    {
      name: "dragging the selection's middle moves it, keeping its length",
      start: selected,
      act: () => {
        drag(strip(), 500, 600);
      },
      shows: "Paused: 12:05:30 to 12:08:00",
    },
    {
      name: "dragging an edge resizes the selection",
      start: selected,
      act: () => {
        drag(screen.getByRole("slider", { name: "End of the time range" }), 700, 800);
      },
      shows: "Paused: 12:04:30 to 12:08:00",
    },
    {
      name: "Back to live resumes following the newest values",
      start: selected,
      act: () => {
        fireEvent.click(screen.getByRole("button", { name: "Back to live" }));
      },
      shows: "Live: the last 10 minutes",
    },
    {
      name: "a double-click resumes too",
      start: selected,
      act: () => {
        fireEvent.doubleClick(strip());
      },
      shows: "Live: the last 10 minutes",
    },
    {
      name: "← on the strip selects the last minute",
      start: undefined,
      act: () => {
        fireEvent.keyDown(strip(), { key: "ArrowLeft" });
      },
      shows: "Paused: 12:09:00 to 12:10:00",
    },
    {
      name: "→ on the strip moves the selection",
      start: selected,
      act: () => {
        fireEvent.keyDown(strip(), { key: "ArrowRight" });
      },
      shows: "Paused: 12:04:40 to 12:07:10",
    },
    {
      name: "← on an edge resizes the selection",
      start: selected,
      act: () => {
        fireEvent.keyDown(screen.getByRole("slider", { name: "Start of the time range" }), {
          key: "ArrowLeft",
        });
      },
      shows: "Paused: 12:04:20 to 12:07:00",
    },
  ])("$name", ({ start, act, shows }) => {
    render(<Harness start={start} />);

    act();

    expect(screen.getByText(shows)).toBeInTheDocument();
  });
});
