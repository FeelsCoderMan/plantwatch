import { backoffDelay } from "@/features/live/backoff";

// Production backoff: 0.5 s doubling to 10 s, each wait jittered to between
// half and all of its ceiling. random is pinned to its extremes.
const backoff = { initialMs: 500, maxMs: 10_000 };

const cases = [
  { name: "first retry, least jitter", attempt: 0, random: 0, wantMs: 250 },
  { name: "first retry, most jitter", attempt: 0, random: 1, wantMs: 500 },
  { name: "second retry waits twice as long", attempt: 1, random: 1, wantMs: 1_000 },
  { name: "fifth retry", attempt: 4, random: 1, wantMs: 8_000 },
  { name: "capped at 10 s", attempt: 5, random: 1, wantMs: 10_000 },
  { name: "still capped long after", attempt: 30, random: 0, wantMs: 5_000 },
];

describe("backoffDelay", () => {
  it.each(cases)("$name", ({ attempt, random, wantMs }) => {
    expect(backoffDelay(attempt, backoff, () => random)).toBe(wantMs);
  });
});
