// What the status line says in each connection state.
export const STATUS_TEXT = {
  fault: "Backend not answering",
  connected: "Backend connected",
  connecting: "Connecting to the backend",
} as const;
