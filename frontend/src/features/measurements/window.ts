import { MS_PER_MINUTE } from "@/lib/constants";

// TrendWindow is the stretch of time every Trend shows, and how far apart two
// Measurements may be before the line breaks.
export type TrendWindow = {
  start: Date;
  end: Date; // now
  minutes: number; // the window's length, for words ("last 10 minutes")
  maxStepMs: number; // a longer step between points is a gap
};

// trendWindow is the window ending now.
export function trendWindow(now: Date, windowMs: number, maxStepMs: number): TrendWindow {
  return {
    start: new Date(now.getTime() - windowMs),
    end: now,
    minutes: Math.round(windowMs / MS_PER_MINUTE),
    maxStepMs,
  };
}
