import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { delay, http, HttpResponse, type HttpResponseResolver } from "msw";
import { BACK_FILL_DELAY_MS, FRESH, OPERATOR_PERMS, VIEWER_PERMS } from "@/test/constants";
import { serveLive, type LiveServer } from "@/test/live";
import {
  byText,
  channels,
  expectScreen,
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
    name: "a viewer sees the states, but can't switch",
    perms: VIEWER_PERMS,
    relays: allOff,
    steps: [{ tile: "Fan 1", shows: ["Off", "Turn on"] }],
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
  it.each(relayCases)("$name", async ({ perms, relays, switchAnswer, steps }) => {
    startAt();
    serveInOrder([() => HttpResponse.json([temperature(26, FRESH)])]);
    serveSession([sessionAs("operator", perms)]);
    server.use(http.get("/api/relays", () => HttpResponse.json(channels(relays))));
    if (switchAnswer) {
      server.use(http.post("/api/relays/:channel", switchAnswer));
    }
    const live = serveLive();

    renderApp();

    for (const { act, tile, shows, hides = [], transient = false } of steps) {
      await act?.(live);
      await expectScreen(inTile(tile), shows, hides, transient);
    }
  });

  it("without write:relay every button is disabled, and the console says why", async () => {
    startAt();
    serveInOrder([() => HttpResponse.json([temperature(26, FRESH)])]);
    serveSession([sessionAs("viewer", VIEWER_PERMS)]);
    serveLive();

    renderApp();

    await expectScreen(byText, ["Your account can view relays but not switch them."], []);
    const buttons = within(await screen.findByRole("region", { name: "Relays" })).getAllByRole(
      "button",
    );
    expect(buttons).toHaveLength(8);
    for (const b of buttons) {
      expect(b).toBeDisabled();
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
