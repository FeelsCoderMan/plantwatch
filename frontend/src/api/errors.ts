import { UNAUTHORIZED_STATUS } from "@/api/constants";
import type { Problem } from "@/api/schema";

// The ways fetching from the backend can fail, kept distinct so the UI can say
// what actually happened instead of one vague error.

// BackendUnreachableError: no answer at all (network down, backend stopped).
export class BackendUnreachableError extends Error {
  constructor(options?: ErrorOptions) {
    super("Backend unreachable", options);
    this.name = "BackendUnreachableError";
  }
}

// BackendErrorAnswer: the backend answered, but with an error status, plus
// the problems it sent when the status alone is ambiguous (e.g. 400): each an
// error code and, for an input, its field.
export class BackendErrorAnswer extends Error {
  readonly status: number;
  readonly problems: Problem[];
  constructor(status: number, problems: Problem[] = []) {
    super(`Backend answered ${String(status)}`);
    this.name = "BackendErrorAnswer";
    this.status = status;
    this.problems = problems;
  }

  // codes are the error codes sent, in order.
  get codes(): string[] {
    return this.problems.map((p) => p.code);
  }
}

// UnreadableAnswerError: the backend answered with data that isn't valid Measurements.
export class UnreadableAnswerError extends Error {
  constructor(options?: ErrorOptions) {
    super("Backend answer is not valid measurements", options);
    this.name = "UnreadableAnswerError";
  }
}

// isSessionRefused reports whether a request was refused for having no valid
// session (401): the session has ended, or never began.
export function isSessionRefused(error: unknown): boolean {
  return error instanceof BackendErrorAnswer && error.status === UNAUTHORIZED_STATUS;
}

// asError turns anything thrown into an Error, so messageFor can explain it.
export function asError(value: unknown): Error {
  return value instanceof Error ? value : new Error(String(value));
}
