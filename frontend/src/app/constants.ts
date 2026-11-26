import { MS_PER_SECOND } from "@/lib/constants";
import type { Connection } from "@/live/liveFeed";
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

// Reconnect backoff after the live connection is lost: the first retry waits
// about RECONNECT_INITIAL_MS, each later one twice as long, up to
// RECONNECT_MAX_MS; every wait is jittered so many consoles don't retry at once.
export const RECONNECT_INITIAL_MS = 500;
export const RECONNECT_MAX_MS = 10_000;

// The backend's poll interval: how often new Measurements arrive, and how
// often age-based labels (Stale) are refreshed.
export const REFRESH_INTERVAL_MS = MS_PER_SECOND;

// A request slower than this counts as the backend being unreachable.
export const REQUEST_TIMEOUT_MS = 2_000;

// A Measurement older than this is Stale: three missed refreshes.
export const STALE_AFTER_MS = 3 * REFRESH_INTERVAL_MS;

// How often the console asks for it (Prometheus is the source, not the live feed).
export const POLL_SUCCESS_REFRESH_MS = 15_000;

// The Grafana dashboard's path, after the Grafana address the app is built with.
export const GRAFANA_DASHBOARD_PATH = "/d/plant-overview";
