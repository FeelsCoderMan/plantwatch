import { RELAYS_PATH } from "@/api/constants";
import { getValidated, postValidated } from "@/api/http";
import { channelJson, relaysJson, type Channel } from "@/api/schema";

// fetchRelays asks for every Channel's last read state.
export async function fetchRelays(timeoutMs: number, signal?: AbortSignal): Promise<Channel[]> {
  return getValidated(RELAYS_PATH, relaysJson, timeoutMs, signal);
}

// switchRelay asks the backend to switch channel and answers the state the
// card confirmed; a failure carries the reason as an error code (502).
export async function switchRelay(
  channel: number,
  on: boolean,
  timeoutMs: number,
): Promise<Channel> {
  return postValidated(`${RELAYS_PATH}/${String(channel)}`, { on }, channelJson, timeoutMs);
}
