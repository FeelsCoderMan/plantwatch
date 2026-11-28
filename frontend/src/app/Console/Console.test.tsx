import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { CONNECTION_STATES, DASHBOARD_TEXT } from "@/app/constants";
import { http, HttpResponse, type HttpResponseResolver } from "msw";
import { FRESH, NOW, OPERATOR_PERMS, TEST_GRAFANA_URL, VIEWER_PERMS } from "@/test/constants";
import { serveLive } from "@/test/live";
import {
  byTextOrLabel,
  expectScreen,
  renderApp,
  serveInOrder,
  serveSession,
  sessionAs,
  startAt,
  temperature,
} from "@/test/panel";
import { server } from "@/test/server";

const switched = {
  id: 1,
  at: "2026-11-25T10:42:07Z",
  type: "relay_switched",
  actor: "operator",
  device: "relay_card",
  details: { channel: 1, label: "Fan 1", on: true },
};

// serveEvents answers /api/events with each answer in turn (the last one
// repeats) and counts how often it is asked.
function serveEvents(...answers: HttpResponseResolver[]): () => number {
  let calls = 0;
  server.use(
    http.get("/api/events", (info) => {
      const answer = answers[Math.min(calls, answers.length - 1)] ?? (() => HttpResponse.json([]));
      calls++;
      return answer(info);
    }),
  );
  return () => calls;
}

// serveEventsCounting answers /api/events with events every time.
function serveEventsCounting(events: object[]): () => number {
  return serveEvents(() => HttpResponse.json(events));
}

function startConsole(perms: string[]) {
  startAt();
  serveInOrder([() => HttpResponse.json([temperature(26, FRESH)])]);
  serveSession([sessionAs("operator", perms)]);
  return serveLive();
}

describe("Console tabs", () => {
  it("opens on the Dashboard, without asking for Events", async () => {
    startConsole(OPERATOR_PERMS);
    const eventCalls = serveEventsCounting([switched]);

    renderApp();

    await expectScreen(byTextOrLabel, ["Fan 1", "Temperature"], ["operator turned Fan 1 on"]);
    expect(screen.getByRole("tab", { name: "Dashboard" })).toHaveAttribute("aria-selected", "true");
    expect(screen.getByRole("tab", { name: "Events" })).toHaveAttribute("aria-selected", "false");
    expect(eventCalls()).toBe(0);
  });

  it("fetches Events only when their tab is opened, then keeps them live", async () => {
    const live = startConsole(OPERATOR_PERMS);
    const eventCalls = serveEventsCounting([switched]);
    renderApp();
    await expectScreen(byTextOrLabel, ["Temperature"], []);

    fireEvent.click(screen.getByRole("tab", { name: "Events" }));

    await expectScreen(byTextOrLabel, ["operator turned Fan 1 on"], ["Temperature"]);
    expect(eventCalls()).toBe(1);
    live.pushEvent({
      ...switched,
      id: 2,
      at: "2026-11-25T10:42:09Z",
      details: { channel: 2, label: "Heater", on: true },
    });
    await expectScreen(
      byTextOrLabel,
      ["operator turned Heater on", "operator turned Fan 1 on"],
      [],
    );
  });

  it("moves between tabs with the arrow keys", async () => {
    startConsole(OPERATOR_PERMS);
    serveEventsCounting([switched]);
    renderApp();
    const dashboard = await screen.findByRole("tab", { name: "Dashboard" });

    fireEvent.keyDown(dashboard, { key: "ArrowRight" });

    expect(screen.getByRole("tab", { name: "Events" })).toHaveAttribute("aria-selected", "true");
    expect(screen.getByRole("tab", { name: "Events" })).toHaveFocus();
    fireEvent.keyDown(screen.getByRole("tab", { name: "Events" }), { key: "ArrowLeft" });
    expect(dashboard).toHaveAttribute("aria-selected", "true");
  });

  it("fetches Events once: going back to the Dashboard and returning doesn't ask again", async () => {
    startConsole(OPERATOR_PERMS);
    const eventCalls = serveEventsCounting([switched]);
    renderApp();
    fireEvent.click(await screen.findByRole("tab", { name: "Events" }));
    await expectScreen(byTextOrLabel, ["operator turned Fan 1 on"], []);

    fireEvent.click(screen.getByRole("tab", { name: "Dashboard" }));
    await expectScreen(byTextOrLabel, ["Temperature"], []);
    fireEvent.click(screen.getByRole("tab", { name: "Events" }));

    await expectScreen(byTextOrLabel, ["operator turned Fan 1 on"], []);
    expect(eventCalls()).toBe(1);
  });

  it("after a reconnect, the Events missed meanwhile are back-filled", async () => {
    const live = startConsole(OPERATOR_PERMS);
    const missed = {
      ...switched,
      id: 2,
      at: "2026-11-25T10:42:09Z",
      details: { channel: 2, label: "Heater", on: true },
    };
    serveEvents(
      () => HttpResponse.json([switched]),
      () => HttpResponse.json([missed, switched]),
    );
    renderApp();
    fireEvent.click(await screen.findByRole("tab", { name: "Events" }));
    await expectScreen(byTextOrLabel, ["operator turned Fan 1 on"], ["operator turned Heater on"]);

    live.dropAll();

    await expectScreen(
      byTextOrLabel,
      ["operator turned Heater on", "operator turned Fan 1 on"],
      [],
    );
  });

  it("a refused Events fetch ends the session", async () => {
    startConsole(OPERATOR_PERMS);
    serveEvents(() => new HttpResponse(null, { status: 401 }));
    renderApp();

    fireEvent.click(await screen.findByRole("tab", { name: "Events" }));

    await expectScreen(byTextOrLabel, ["Your session has ended. Sign in again."], ["Sign out"]);
  });

  it("a failed Events fetch says so in the tab", async () => {
    startConsole(OPERATOR_PERMS);
    serveEvents(() => new HttpResponse(null, { status: 500 }));
    renderApp();

    fireEvent.click(await screen.findByRole("tab", { name: "Events" }));

    await expectScreen(byTextOrLabel, ["The server ran into a problem. Try again shortly."], []);
  });

  it("every tab controls a panel that exists, which can take focus", async () => {
    startConsole(OPERATOR_PERMS);
    serveEventsCounting([]);
    renderApp();
    await screen.findByRole("tab", { name: "Events" });

    for (const tab of screen.getAllByRole("tab")) {
      const panel = document.getElementById(tab.getAttribute("aria-controls") ?? "");
      expect(panel).toHaveAttribute("role", "tabpanel");
      expect(panel).toHaveAttribute("aria-labelledby", tab.id);
      expect(panel).toHaveAttribute("tabindex", "0");
    }
  });

  it("links to the Grafana dashboard, in a new tab", async () => {
    startConsole(OPERATOR_PERMS);
    renderApp();

    const link = await screen.findByRole("link", { name: "Open the Grafana dashboard" });

    expect(link).toHaveAttribute("href", `${TEST_GRAFANA_URL}/d/plant-overview`);
    expect(link).toHaveAttribute("target", "_blank");
  });

  it("offers no Grafana link when the build has no Grafana address", async () => {
    vi.stubEnv("VITE_GRAFANA_URL", "");
    startConsole(OPERATOR_PERMS);
    renderApp();

    await screen.findByRole("tab", { name: "Dashboard" });

    expect(screen.queryByRole("link", { name: "Open the Grafana dashboard" })).toBeNull();
  });

  it("offers no Events tab to a session that can't read Events", async () => {
    startConsole(OPERATOR_PERMS.filter((p) => p !== "read:events"));
    renderApp();

    await expectScreen(byTextOrLabel, ["Temperature"], []);
    expect(screen.queryByRole("tab", { name: "Events" })).toBeNull();
  });
});

// The Dashboard's sections, by their accessible names.
const SECTIONS = ["Devices", "Latest measurements", "Fan control", "Relays"];

// Each Dashboard section shows only for a session holding its own read
// Capability, or one line when it holds none; the live stream opens for any
// one Capability it carries.
describe("Dashboard per Capability", () => {
  it.each([
    { perms: ["read:device_status"], shown: ["Devices"], live: true },
    { perms: ["read:sensor"], shown: ["Latest measurements"], live: true },
    { perms: ["read:relay"], shown: ["Fan control", "Relays"], live: true },
    {
      perms: ["read:sensor", "read:relay"],
      shown: ["Latest measurements", "Fan control", "Relays"],
      live: true,
    },
    { perms: VIEWER_PERMS, shown: SECTIONS, live: true },
    { perms: ["read:events"], shown: [], live: true },
    { perms: [], shown: [], live: false },
    { perms: ["read:users"], shown: [], live: false },
    { perms: ["write:relay"], shown: [], live: false },
  ])("$perms: shows $shown, live: $live", async ({ perms, shown, live }) => {
    const liveServer = startConsole(perms);
    renderApp();

    await screen.findByRole("tab", { name: "Dashboard" });
    if (live) {
      await waitFor(() => {
        expect(liveServer.connections()).toBeGreaterThan(0);
      });
    } else {
      expect(await screen.findByText(CONNECTION_STATES.notAllowed.label)).toBeVisible();
      expect(liveServer.connections()).toBe(0);
    }
    expect(shownSections()).toEqual(shown);
    expect(screen.queryByText(DASHBOARD_TEXT.nothingShared) !== null).toBe(isEmpty(shown));
  });

  it("asks only for what the session may read, so a refused request never shows as a problem", async () => {
    startConsole(["read:sensor"]);
    let deviceCalls = 0;
    server.use(
      http.get("/api/devices", () => {
        deviceCalls++;
        return new HttpResponse(null, { status: 403 });
      }),
    );
    renderApp();

    await expectScreen(
      byTextOrLabel,
      ["Temperature"],
      ["The server ran into a problem. Try again shortly."],
    );
    expect(deviceCalls).toBe(0);
  });

  it("a refresh that takes away Events while they are open shows the Dashboard", async () => {
    startAt();
    serveInOrder([() => HttpResponse.json([temperature(26, FRESH)])]);
    serveEventsCounting([switched]);
    const soon = new Date(NOW.getTime() + 300).toISOString(); // refreshed after 240 ms (80%)
    serveSession([sessionAs("operator", OPERATOR_PERMS, soon)], undefined, [
      sessionAs(
        "operator",
        OPERATOR_PERMS.filter((p) => p !== "read:events"),
      ),
    ]);
    serveLive();
    renderApp();
    fireEvent.click(await screen.findByRole("tab", { name: "Events" }));
    expect(await screen.findByText("operator turned Fan 1 on")).toBeVisible();

    await waitFor(() => {
      expect(screen.queryByRole("tab", { name: "Events" })).toBeNull();
    });
    expect(screen.getByRole("tab", { name: "Dashboard" })).toHaveAttribute("aria-selected", "true");
    expect(await screen.findByRole("region", { name: "Relays" })).toBeVisible();
  });
});

// shownSections names the Dashboard sections on screen, in SECTIONS' order.
function shownSections(): string[] {
  return SECTIONS.filter((name) => screen.queryByRole("region", { name }) !== null);
}

// isEmpty reports whether no section is expected.
function isEmpty(sections: readonly string[]): boolean {
  return sections.length === 0;
}

// Each section's "ⓘ" explains, in place, every state that section can show.
describe("State explanations", () => {
  it.each([
    {
      button: "What the connection states mean",
      title: "Live connection",
      words: [
        "Receiving live updates",
        "Connecting to the server",
        "Live updates lost, reconnecting",
      ],
    },
    {
      button: "What the device states mean",
      title: "Device states",
      words: ["Online", "Degraded", "Offline", "Waiting for the first poll"],
    },
    {
      button: "What Fan control's modes mean",
      title: "Fan control modes",
      words: ["Auto", "Manual", "Holding"],
    },
    {
      button: "What the relay states mean",
      title: "Relay states",
      words: ["On", "Off", "Unknown", "Auto"],
    },
  ])("$button: opens $title with every state", async ({ button, title, words }) => {
    startConsole(OPERATOR_PERMS);
    renderApp();

    fireEvent.click(await screen.findByRole("button", { name: button }));

    const dialog = screen.getByRole("dialog", { name: title });
    for (const word of words) {
      expect(within(dialog).getByText(word, { exact: true })).toBeInTheDocument();
    }
  });
});
