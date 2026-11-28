import { MS_PER_SECOND } from "@/lib/constants";
import type { Connection } from "@/live/liveFeed";
import type { Tab } from "@/app/Tabs/Tabs";
import type { LegendEntry } from "@/components/StateLegend/StateLegend";
import type { Capability } from "@/api/schema";

// Every state of the live connection: what the status line says, its colour,
// and what it means (shown in its explanation, in this order).
export const CONNECTION_STATES = {
  live: {
    label: "Receiving live updates",
    tone: "ok",
    meaning: "New values appear as soon as the server reads them.",
  },
  connecting: {
    label: "Connecting to the server",
    tone: "caution",
    meaning: "The console is opening its live connection to the server.",
  },
  lost: {
    label: "Live updates lost, reconnecting",
    tone: "fault",
    meaning:
      "The live connection dropped. The console reconnects by itself; the last values stay and turn Stale.",
  },
  notAllowed: {
    label: "Your account can't see live updates.",
    tone: "caution",
    meaning:
      "Your account has no access to live updates. Ask an admin for it; the rest of the console keeps working, and live updates start once it is granted.",
  },
} as const satisfies Record<Connection, LegendEntry>;

// The live status's explanation button.
export const STATUS_LEGEND_TEXT = {
  name: "What the connection states mean",
  title: "Live connection",
} as const;

// A session's access token is refreshed once this share of the time it has
// left has passed: for a fresh token, 4 of its 5 minutes.
export const RENEW_AT_SHARE = 0.8;

// The longest a browser timer can wait (2^31 - 1 ms); longer delays fire at once.
export const MAX_TIMER_MS = 2_147_483_647;

// What the sign-in screen says when the operator lands there.
export const SESSION_TEXT = {
  ended: "Your session has ended. Sign in again.",
} as const;

// The signed-in console's tabs, in order; Dashboard opens on sign-in.
export const CONSOLE_TABS: readonly Tab<ConsoleTab>[] = [
  { id: "dashboard", label: "Dashboard" },
  { id: "events", label: "Events" },
  { id: "admin", label: "Admin panel" },
];

// ConsoleTab names one of the console's tabs.
export type ConsoleTab = "dashboard" | "events" | "admin";

// What each tab but the Dashboard needs the session to hold.
export const TAB_NEEDS = {
  events: "read:events",
  admin: "read:users",
} as const satisfies Partial<Record<ConsoleTab, Capability>>;

// What each Dashboard section needs the session to hold.
export const SECTION_NEEDS = {
  devices: "read:device_status",
  measurements: "read:sensor",
  fanControl: "read:relay", // the fans are relay Channels
  relays: "read:relay",
} as const satisfies Record<string, Capability>;

// What the Dashboard says to a session that may read none of its sections.
export const DASHBOARD_TEXT = {
  nothingShared: "Nothing has been shared with you yet. Ask your administrator for access.",
} as const;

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
