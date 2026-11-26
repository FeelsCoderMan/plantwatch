import { useEffect, useState } from "react";
import { asError } from "@/api/errors";
import { fetchPollSuccess } from "@/api/pollSuccess";
import type { PollSuccess } from "@/api/schema";

// PollSuccessState is what the console knows of poll success: the last
// answer, if any, and why the latest ask failed, if it did. A failed ask
// keeps the last answer on screen (it never flickers).
export type PollSuccessState = { ratios: PollSuccess | undefined; problem: Error | undefined };

// usePollSuccess asks for each Device's poll success now and every
// refreshMs; each answer replaces the last.
export function usePollSuccess(requestTimeoutMs: number, refreshMs: number): PollSuccessState {
  const [state, setState] = useState<PollSuccessState>({ ratios: undefined, problem: undefined });
  useEffect(() => {
    const controller = new AbortController();
    const ask = () => {
      fetchPollSuccess(requestTimeoutMs, controller.signal).then(
        (ratios) => {
          setState({ ratios, problem: undefined });
        },
        (error: unknown) => {
          if (!controller.signal.aborted) {
            setState((last) => ({ ratios: last.ratios, problem: asError(error) }));
          }
        },
      );
    };
    ask();
    const timer = setInterval(ask, refreshMs);
    return () => {
      clearInterval(timer);
      controller.abort();
    };
  }, [requestTimeoutMs, refreshMs]);
  return state;
}
