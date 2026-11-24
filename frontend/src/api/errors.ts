// The ways fetching from the backend can fail, kept distinct so the UI can say
// what actually happened instead of one vague error.

// BackendUnreachableError: no answer at all (network down, backend stopped).
export class BackendUnreachableError extends Error {
  constructor(options?: ErrorOptions) {
    super("Backend unreachable", options);
    this.name = "BackendUnreachableError";
  }
}

// BackendErrorAnswer: the backend answered, but with an error status.
export class BackendErrorAnswer extends Error {
  readonly status: number;
  constructor(status: number) {
    super(`Backend answered ${String(status)}`);
    this.name = "BackendErrorAnswer";
    this.status = status;
  }
}

// UnreadableAnswerError: the backend answered with data that isn't valid Measurements.
export class UnreadableAnswerError extends Error {
  constructor(options?: ErrorOptions) {
    super("Backend answer is not valid measurements", options);
    this.name = "UnreadableAnswerError";
  }
}
