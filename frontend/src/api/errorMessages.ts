import { BackendErrorAnswer, isSessionRefused, UnreadableAnswerError } from "@/api/errors";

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
  404: "The requested information wasn't found.",
  503: "The server is temporarily unavailable. Try again shortly.",
};

// Text when no answer arrived at all (network, stopped backend, time limit).
const UNREACHABLE = "Can't connect to the server.";

// Text when an answer arrived but isn't valid Measurements.
const UNREADABLE = "Received data the console can't display.";

// Text for any error status without its own entry (e.g. 500). The status
// itself is never shown: it means nothing to an operator.
const SERVER_PROBLEM = "The server ran into a problem. Try again shortly.";

// Text when sign-in is refused: it names neither field, so it can't tell
// anyone whether a username exists.
const WRONG_CREDENTIALS = "Wrong username or password.";

// signInMessage is the sentence for a failed sign-in.
export function signInMessage(error: Error): string {
  return isSessionRefused(error) ? WRONG_CREDENTIALS : messageFor(error);
}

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
  return byCode ?? STATUS_MESSAGES[error.status] ?? SERVER_PROBLEM;
}

function isText(value: string | undefined): value is string {
  return value !== undefined;
}

// Text for each Device last-error code (GET /api/devices, device_status).
const DEVICE_ERROR_MESSAGES: Readonly<Record<string, string>> = {
  timeout: "No answer within the time limit.",
  connection_failed: "Can't connect to the device.",
  malformed_response: "The device sent a response that couldn't be read.",
  modbus_exception: "The device refused the request.",
  out_of_range: "The device reported an impossible value.",
};

// Why switching a Channel failed, by the error code the backend sends (502).
const RELAY_FAILURE_REASONS: Readonly<Record<string, string>> = {
  relay_unreachable: "the relay card didn't answer",
  relay_rejected: "the relay card refused",
  readback_mismatch: "the relay card didn't take the new state",
  auto_control_active: "Fan control drives it in Auto",
};

// The reason for a relay failure code this console doesn't know yet.
const UNKNOWN_RELAY_FAILURE = "the relay card failed";

// relayFailureReason is why a switch failed, as words that finish a sentence.
export function relayFailureReason(code: string): string {
  return RELAY_FAILURE_REASONS[code] ?? UNKNOWN_RELAY_FAILURE;
}

// switchMessage is what a Channel's tile says when switching it failed.
export function switchMessage(error: Error): string {
  const code = error instanceof BackendErrorAnswer ? error.codes.find(isText) : undefined;
  return code === undefined ? messageFor(error) : `Couldn't switch: ${relayFailureReason(code)}.`;
}

// Text for a Device error code this console doesn't know yet.
const UNKNOWN_DEVICE_ERROR = "The device failed for an unrecognised reason.";

// deviceErrorMessage turns a Device's last-error code into the sentence shown.
export function deviceErrorMessage(code: string): string {
  return DEVICE_ERROR_MESSAGES[code] ?? UNKNOWN_DEVICE_ERROR;
}

// Why the backend refused an input, by error code (shown under its field).
const FIELD_MESSAGES: Readonly<Record<string, string>> = {
  band_too_narrow: "Must be at least 0.5 °C above the off temperature.",
  out_of_range: "Must be between 18.0 and 35.0 °C.",
  too_precise: "Use one decimal place at most.",
  required: "Enter a temperature.",
};

// fieldMessage explains why an input was refused, if this console knows the code.
export function fieldMessage(code: string): string | undefined {
  return FIELD_MESSAGES[code];
}
