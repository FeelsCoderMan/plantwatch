import type { Connection } from "@/features/live/liveFeed";

// What the status line says in each state of the live connection.
export const STATUS_TEXT: Readonly<Record<Connection, string>> = {
  connecting: "Connecting to the server",
  live: "Receiving live updates",
  lost: "Live updates lost, reconnecting",
};

// What the sign-in screen says when the operator lands there.
export const SESSION_TEXT = {
  ended: "Your session has ended. Sign in again.",
} as const;
