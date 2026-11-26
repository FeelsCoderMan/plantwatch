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

// formatTimestamp renders a moment as a local date and 24-hour time,
// year first, e.g. 2026-11-25 10:42:06: unambiguous in every locale, so a
// log that spans days can be read and sorted by eye.
export function formatTimestamp(moment: Date): string {
  const date = [
    moment.getFullYear(),
    twoDigits(moment.getMonth() + 1),
    twoDigits(moment.getDate()),
  ].join("-");
  return `${date} ${formatClock(moment)}`;
}

// twoDigits pads a day or month to two digits (7 → 07).
function twoDigits(n: number): string {
  return String(n).padStart(2, "0");
}

// celsius writes a temperature as the console does everywhere: tenths, °C.
export function celsius(t: number): string {
  return `${formatValue(t)} °C`;
}

// deviceLabel names a Device for people; unknown ones show their own name.
export function deviceLabel(device: string): string {
  return DEVICE_LABELS[device] ?? device;
}
