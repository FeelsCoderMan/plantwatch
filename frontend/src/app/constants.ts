import type { Connection } from "@/features/live/liveFeed";

// What the status line says in each state of the live connection.
export const STATUS_TEXT: Readonly<Record<Connection, string>> = {
  connecting: "Connecting to the backend",
  live: "Receiving live updates",
  lost: "Live updates lost, reconnecting",
};
