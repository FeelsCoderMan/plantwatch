import { DECIMALS, DEVICE_LABELS } from "@/lib/constants";

const clockFormat = new Intl.DateTimeFormat(undefined, {
  hour: "2-digit",
  minute: "2-digit",
  second: "2-digit",
  hourCycle: "h23",
});

// formatValue renders a value the way Devices report it: tenths.
export function formatValue(value: number): string {
  return value.toFixed(DECIMALS);
}

// formatClock renders a moment as a 24-hour wall-clock time, e.g. 10:42:06.
export function formatClock(moment: Date): string {
  return clockFormat.format(moment);
}

// celsius writes a temperature as the console does everywhere: tenths, °C.
export function celsius(t: number): string {
  return `${formatValue(t)} °C`;
}

// deviceLabel names a Device for people; unknown ones show their own name.
export function deviceLabel(device: string): string {
  return DEVICE_LABELS[device] ?? device;
}
