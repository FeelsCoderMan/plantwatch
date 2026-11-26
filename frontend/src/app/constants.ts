import type { Connection } from "@/features/live/liveFeed";
import type { Tab } from "@/app/Tabs/Tabs";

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

// The signed-in console's tabs, in order; Dashboard opens on sign-in.
export const CONSOLE_TABS: readonly Tab<ConsoleTab>[] = [
  { id: "dashboard", label: "Dashboard" },
  { id: "events", label: "Events" },
];

// ConsoleTab names one of the console's tabs.
export type ConsoleTab = "dashboard" | "events";

// ARROW_STEPS maps ← / → in a tab list to one tab back / forward.
export const ARROW_STEPS: Readonly<Record<string, number>> = { ArrowLeft: -1, ArrowRight: 1 };

// What the header's link to the Grafana dashboard says.
export const GRAFANA_LINK_TEXT = "Open the Grafana dashboard";
