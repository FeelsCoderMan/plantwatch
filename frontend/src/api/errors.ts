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
// the error codes it sent when the status alone is ambiguous (e.g. 400).
export class BackendErrorAnswer extends Error {
  readonly status: number;
  readonly codes: string[];
  constructor(status: number, codes: string[] = []) {
    super(`Backend answered ${String(status)}`);
    this.name = "BackendErrorAnswer";
    this.status = status;
    this.codes = codes;
  }
}

// UnreadableAnswerError: the backend answered with data that isn't valid Measurements.
export class UnreadableAnswerError extends Error {
  constructor(options?: ErrorOptions) {
    super("Backend answer is not valid measurements", options);
    this.name = "UnreadableAnswerError";
  }
}
