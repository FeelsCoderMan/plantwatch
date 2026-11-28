import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { delay, http, HttpResponse, type HttpResponseResolver } from "msw";
import { BACK_FILL_DELAY_MS, FRESH, OPERATOR_PERMS, VIEWER_PERMS } from "@/test/constants";
import { serveLive, type LiveServer } from "@/test/live";
import {
  byText,
  channels,
  expectScreen,
  fanControl,
  renderApp,
  serveInOrder,
  serveSession,
  sessionAs,
  startAt,
  temperature,
} from "@/test/panel";
import { server } from "@/test/server";

// The Relays section: every Channel's confirmed state, and switching one
// only ever shows what the card confirmed.
type RelayCase = {
  name: string;
  perms: string[];
  fanMode?: "auto" | "manual"; // Fan control's Mode; Manual unless a case is about Auto
  rules?: object[]; // GET /api/fan-control in full, when a case is about several rules
  relays: (boolean | null)[];
  switchAnswer?: HttpResponseResolver; // POST /api/relays/:channel
  steps: {
    act?: (live: LiveServer) => void | Promise<void>;
    tile: string;
    shows: string[];
    hides?: string[];
    transient?: boolean; // a passing state: don't require it to hold steady
  }[];
};

const allOff = [false, false, false, false, false, false, false, false];

const relayCases: RelayCase[] = [
  {
    name: "each Channel shows its label and confirmed state",
    perms: OPERATOR_PERMS,
    relays: [true, false, null, false, false, false, false, false],
    steps: [
      { tile: "Fan 1", shows: ["On", "Turn off"], hides: ["Off", "Unknown"] },
      { tile: "Heater", shows: ["Off", "Turn on"], hides: ["On"] },
      { tile: "Lighting", shows: ["Unknown"], hides: ["On", "Off"] },
    ],
  },
  {
    name: "switching shows Switching… and changes the state only once confirmed",
    perms: OPERATOR_PERMS,
    relays: allOff,
    switchAnswer: async () => {
      await delay(BACK_FILL_DELAY_MS);
      return HttpResponse.json({ channel: 1, label: "Fan 1", on: true });
    },
    steps: [
      {
        act: () => clickIn("Fan 1"),
        tile: "Fan 1",
        shows: ["Switching…", "Off"],
        hides: ["Turn on"],
        transient: true,
      },
      { tile: "Fan 1", shows: ["On", "Turn off"], hides: ["Switching…"] },
    ],
  },
  {
    name: "a failed switch says why and keeps the confirmed state",
    perms: OPERATOR_PERMS,
    relays: allOff,
    switchAnswer: () => HttpResponse.json({ error_code: "relay_unreachable" }, { status: 502 }),
    steps: [
      {
        act: () => clickIn("Heater"),
        tile: "Heater",
        shows: ["Couldn't switch: the relay card didn't answer.", "Off", "Turn on"],
        hides: ["Switching…"],
      },
    ],
  },
  {
    name: "in Auto the fan's tile says so, with nothing to press; the others switch as usual",
    perms: OPERATOR_PERMS,
    fanMode: "auto",
    relays: allOff,
    steps: [
      { tile: "Fan 1", shows: ["Off", "Auto", "Fan control switches it"], hides: ["Turn on"] },
      { tile: "Heater", shows: ["Off", "Turn on"], hides: ["Auto"] },
    ],
  },
  {
    name: "every Channel an Auto rule drives is Auto; a Manual rule's isn't",
    perms: OPERATOR_PERMS,
    rules: [
      fanControl({ mode: "manual" }),
      fanControl({
        rule: "booster",
        channels: [
          { channel: 7, label: "Spare 7" },
          { channel: 5, label: "Pump" },
        ],
      }),
    ],
    relays: allOff,
    steps: [
      { tile: "Spare 7", shows: ["Off", "Auto"], hides: ["Turn on"] },
      { tile: "Pump", shows: ["Off", "Auto"], hides: ["Turn on"] },
      { tile: "Fan 1", shows: ["Off", "Turn on"], hides: ["Auto"] },
    ],
  },
  {
    name: "in Manual the fan's tile has its button",
    perms: OPERATOR_PERMS,
    fanMode: "manual",
    relays: allOff,
    steps: [{ tile: "Fan 1", shows: ["Off", "Turn on"], hides: ["Auto"] }],
  },
  {
    name: "a viewer sees the states, with nothing to press",
    perms: VIEWER_PERMS,
    relays: allOff,
    steps: [{ tile: "Fan 1", shows: ["Off"], hides: ["Turn on", "Turn off"] }],
  },
  {
    name: "a relay_states push updates the tiles",
    perms: OPERATOR_PERMS,
    relays: allOff,
    steps: [
      { tile: "Aux Power", shows: ["Off"] }, // the console is live before the push
      {
        act: (live) => {
          live.pushRelayStates(channels([false, false, false, true, false, false, false, false]));
        },
        tile: "Aux Power",
        shows: ["On"],
        hides: ["Off"],
      },
    ],
  },
  {
    name: "a card that stops answering makes every tile Unknown at once",
    perms: OPERATOR_PERMS,
    relays: [true, false, false, false, false, false, false, false],
    steps: [
      { tile: "Fan 1", shows: ["On"] },
      {
        act: (live) => {
          live.pushRelayStates(channels([null, null, null, null, null, null, null, null]));
        },
        tile: "Fan 1",
        shows: ["Unknown"],
        hides: ["On"],
      },
    ],
  },
];

describe("Relays", () => {
  it.each(relayCases)(
    "$name",
    async ({ perms, fanMode = "manual", rules, relays, switchAnswer, steps }) => {
      startAt();
      serveInOrder([() => HttpResponse.json([temperature(26, FRESH)])]);
      serveSession([sessionAs("operator", perms)]);
      server.use(
        http.get("/api/relays", () => HttpResponse.json(channels(relays))),
        http.get("/api/fan-control", () =>
          HttpResponse.json(rules ?? [fanControl({ mode: fanMode })]),
        ),
      );
      if (switchAnswer) {
        server.use(http.post("/api/relays/:channel", switchAnswer));
      }
      const live = serveLive();

      renderApp();

      for (const { act, tile, shows, hides = [], transient = false } of steps) {
        await act?.(live);
        await expectScreen(inTile(tile), shows, hides, transient);
      }
    },
  );

  it.each([
    { name: "a Channel that is on shows it in colour", tile: "Fan 1", state: "on" },
    { name: "a Channel that is off shows it in grey", tile: "Heater", state: "off" },
    {
      name: "a Channel the card can't confirm shows it hatched",
      tile: "Lighting",
      state: "unknown",
    },
  ])("$name", async ({ tile, state }) => {
    startAt();
    serveInOrder([() => HttpResponse.json([temperature(26, FRESH)])]);
    serveSession([sessionAs("operator", OPERATOR_PERMS)]);
    server.use(
      http.get("/api/relays", () =>
        HttpResponse.json(channels([true, false, null, false, false, false, false, false])),
      ),
      http.get("/api/fan-control", () => HttpResponse.json([fanControl({ mode: "manual" })])),
    );
    serveLive();

    renderApp();

    const t = await screen.findByRole("group", { name: tile });
    await waitFor(() => {
      expect(t).toHaveAttribute("data-state", state);
    });
  });

  it("without write:relay the tiles show states only: no buttons, no explanation", async () => {
    startAt();
    serveInOrder([() => HttpResponse.json([temperature(26, FRESH)])]);
    serveSession([sessionAs("viewer", VIEWER_PERMS)]);
    serveLive();

    renderApp();

    await expectScreen(byText, ["Fan 1"], ["Your account can view relays but not switch them."]);
    const relays = await screen.findByRole("region", { name: "Relays" });
    for (const tile of within(relays).getAllByRole("group")) {
      expect(within(tile).queryAllByRole("button")).toHaveLength(0); // only the section's "ⓘ" remains
    }
  });
});

// clickIn presses the button in the Channel's tile, once the tile is there
// and its button can be pressed.
async function clickIn(label: string) {
  const tile = await screen.findByRole("group", { name: label });
  const button = within(tile).getByRole("button");
  await waitFor(() => {
    expect(button).toBeEnabled();
  });
  fireEvent.click(button);
}

// inTile finds text only inside one Channel's tile.
function inTile(label: string) {
  const tile = () => screen.queryByRole("group", { name: label });
  return {
    find: async (text: string) => {
      const t = await screen.findByRole("group", { name: label });
      return within(t)
        .findAllByText(text, { exact: true })
        .catch(() => []);
    },
    query: (text: string) => {
      const t = tile();
      return t ? within(t).queryAllByText(text, { exact: true }) : [];
    },
  };
}
