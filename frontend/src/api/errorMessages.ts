import { BackendErrorAnswer, UnreadableAnswerError } from "@/api/errors";

// The one place failure text lives (CODING_STANDARDS rule 8/11). The backend
// sends a status, plus error codes only when the status is ambiguous (400);
// what people read is decided here, never taken from a response body.

// Text for each error code the backend can send with a 400.
const ERROR_CODE_MESSAGES: Readonly<Record<string, string>> = {
  required: "A required value was missing from the request.",
  invalid_timestamp: "A time in the request isn't a valid date and time.",
  window_not_increasing: "The requested time window ends before it starts.",
  window_too_long: "The requested time window is longer than one hour.",
};

// Text for failures whose status says it all.
const STATUS_MESSAGES: Readonly<Record<number, string>> = {
  404: "The backend doesn't know this request.",
  503: "The backend is running but can't reach its database (503).",
};

// Text when no answer arrived at all (network, stopped backend, time limit).
const UNREACHABLE = "Can't reach the backend.";

// Text when an answer arrived but isn't valid Measurements.
const UNREADABLE = "The backend sent measurements in a format this console can't read.";

// messageFor turns any failure into the sentence shown to the operator.
export function messageFor(error: Error): string {
  if (error instanceof BackendErrorAnswer) {
    return answerMessage(error);
  }
  if (error instanceof UnreadableAnswerError) {
    return UNREADABLE;
  }
  return UNREACHABLE; // BackendUnreachableError, and anything unexpected
}

// answerMessage explains an error answer: by its first known code, else by status.
function answerMessage(error: BackendErrorAnswer): string {
  const byCode = error.codes.map((code) => ERROR_CODE_MESSAGES[code]).find(isText);
  return byCode ?? STATUS_MESSAGES[error.status] ?? genericFor(error.status);
}

// genericFor is the text for any error status without its own entry (e.g. 500).
function genericFor(status: number): string {
  return `The backend answered with an error (${String(status)}).`;
}

function isText(value: string | undefined): value is string {
  return value !== undefined;
}

// Text for each Device last-error code (GET /api/devices, device_status).
const DEVICE_ERROR_MESSAGES: Readonly<Record<string, string>> = {
  timeout: "No answer within the time limit.",
  connection_failed: "Can't connect to the device.",
  malformed_response: "The device sent a response this console can't read.",
  modbus_exception: "The device refused the request.",
  out_of_range: "The device reported an impossible value.",
};

// Text for a Device error code this console doesn't know yet.
const UNKNOWN_DEVICE_ERROR = "The device failed for an unrecognised reason.";

// deviceErrorMessage turns a Device's last-error code into the sentence shown.
export function deviceErrorMessage(code: string): string {
  return DEVICE_ERROR_MESSAGES[code] ?? UNKNOWN_DEVICE_ERROR;
}
