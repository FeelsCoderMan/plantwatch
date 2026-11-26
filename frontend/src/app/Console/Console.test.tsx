import { fireEvent, screen, within } from "@testing-library/react";
import { http, HttpResponse, type HttpResponseResolver } from "msw";
import { FRESH, OPERATOR_PERMS, TEST_GRAFANA_URL } from "@/test/constants";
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
