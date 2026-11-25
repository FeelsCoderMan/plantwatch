import "@testing-library/jest-dom/vitest";
import "vitest-canvas-mock"; // jsdom has no canvas; uPlot draws on one
import { cleanup } from "@testing-library/react";
import { server } from "@/test/server";

// jsdom lacks matchMedia and ResizeObserver; uPlot needs both. Minimal stand-ins:
// no media query ever matches, and nothing is ever resized.
// uPlot only reads .matches and subscribes with add/removeEventListener.
window.matchMedia = (query: string) =>
  ({
    matches: false,
    media: query,
    onchange: null,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    dispatchEvent: () => false,
  }) as unknown as MediaQueryList;
globalThis.ResizeObserver = class {
  observe() {}
  unobserve() {}
  disconnect() {}
};

beforeAll(() => {
  server.listen({ onUnhandledFrame: "error" }); // any request without a handler fails the test
});
afterEach(() => {
  cleanup();
  server.resetHandlers();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});
afterAll(() => {
  server.close();
});
