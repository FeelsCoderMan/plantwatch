import { MS_PER_SECOND } from "@/lib/constants";

// toSeconds converts a moment to Unix seconds (uPlot's time unit).
export function toSeconds(moment: Date): number {
  return moment.getTime() / MS_PER_SECOND;
}

// fromSeconds converts Unix seconds back to a moment.
export function fromSeconds(seconds: number): Date {
  return new Date(seconds * MS_PER_SECOND);
}
