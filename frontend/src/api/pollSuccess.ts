import { POLL_SUCCESS_PATH } from "@/api/constants";
import { getValidated } from "@/api/http";
import { pollSuccessJson, type PollSuccess } from "@/api/schema";

// fetchPollSuccess asks for each Device's poll success, from Prometheus.
export async function fetchPollSuccess(
  timeoutMs: number,
  signal?: AbortSignal,
): Promise<PollSuccess> {
  return getValidated(POLL_SUCCESS_PATH, pollSuccessJson, timeoutMs, signal);
}
