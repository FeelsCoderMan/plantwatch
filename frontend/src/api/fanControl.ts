import { FAN_CONTROL_PATH } from "@/api/constants";
import { getValidated, putValidated } from "@/api/http";
import { fanControlJson, fanControlsJson, type FanControl, type FanMode } from "@/api/schema";

// BandInput is a Band as typed: a threshold left empty is null (missing).
export type BandInput = { lower: number | null; upper: number | null };

// fetchFanControls asks for every Fan control rule's settings and the fans
// each drives.
export async function fetchFanControls(
  timeoutMs: number,
  signal?: AbortSignal,
): Promise<FanControl[]> {
  return getValidated(FAN_CONTROL_PATH, fanControlsJson, timeoutMs, signal);
}

// saveFanControl saves rule's mode and band, based on the version the editor
// started from; someone else's save since then is a 409 settings_changed,
// and a Band conflicting with another rule on a shared fan a 409 rules_conflict.
export async function saveFanControl(
  rule: string,
  mode: FanMode,
  band: BandInput,
  basedOn: number,
  timeoutMs: number,
): Promise<FanControl> {
  const body = { mode, lower: band.lower, upper: band.upper, version: basedOn };
  return putValidated(
    `${FAN_CONTROL_PATH}/${encodeURIComponent(rule)}`,
    body,
    fanControlJson,
    timeoutMs,
  );
}
