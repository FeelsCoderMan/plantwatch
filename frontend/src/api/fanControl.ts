import { FAN_CONTROL_PATH } from "@/api/constants";
import { getValidated, putValidated } from "@/api/http";
import { fanControlJson, type FanControl, type FanMode } from "@/api/schema";

// BandInput is a Band as typed: a threshold left empty is null (missing).
export type BandInput = { lower: number | null; upper: number | null };

// fetchFanControl asks for Fan control's settings and the fan they drive.
export async function fetchFanControl(
  timeoutMs: number,
  signal?: AbortSignal,
): Promise<FanControl> {
  return getValidated(FAN_CONTROL_PATH, fanControlJson, timeoutMs, signal);
}

// saveFanControl saves mode and band, based on the version the editor
// started from; someone else's save since then is a 409 settings_changed.
export async function saveFanControl(
  mode: FanMode,
  band: BandInput,
  basedOn: number,
  timeoutMs: number,
): Promise<FanControl> {
  const body = { mode, lower: band.lower, upper: band.upper, version: basedOn };
  return putValidated(FAN_CONTROL_PATH, body, fanControlJson, timeoutMs);
}
