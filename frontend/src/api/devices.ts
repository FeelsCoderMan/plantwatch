import { DEVICES_PATH } from "@/api/constants";
import { getValidated } from "@/api/http";
import { devicesJson, type DeviceHealth } from "@/api/schema";

// fetchDevices asks for every Device's health, with the same validation and
// failure kinds as the Measurement endpoints.
export async function fetchDevices(
  timeoutMs: number,
  signal?: AbortSignal,
): Promise<DeviceHealth[]> {
  return getValidated(DEVICES_PATH, devicesJson, timeoutMs, signal);
}
