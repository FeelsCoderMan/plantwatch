import { delay, HttpResponse, type HttpResponseResolver } from "msw";
import { BACK_FILL_DELAY_MS, FRESH, NOW, REQUEST_TIMEOUT_MS } from "@/test/constants";
import { serveLive, type LiveServer } from "@/test/live";
import {
  byTextOrLabel,
  expectScreen,
  nthOrLast,
  renderConsole,
  serveInOrder,
  startAt,
  temperature,
} from "@/test/panel";

// The live flow seen from the console: the backend's WebSocket is faked at the
// network with MSW, the REST back-fill too. Each step acts on the fake backend,
// then checks the screen (texts, or a Trend's caption and Caution mark).
type Step = {
  act?: (live: LiveServer) => void;
  shows: string[];
  hides?: string[];
  transient?: boolean; // a passing state: don't require it to hold steady
};

type LiveCase = {
  name: string;
  latest: HttpResponseResolver[]; // one per back-fill, in order; the last repeats
  histories?: object[][]; // the Trend back-fill's answers, one per back-fill, in order; the last repeats
  refused?: boolean; // the backend refuses WebSocket connections from the start
  steps: Step[];
};

// A Trend caption for temperature points from `from` to `to`.
function caption(count: string, from: string, to: string, range: string): string {
  return `Temperature, last 10 minutes: ${count} from ${from} to ${to}, ranging ${range} °C.`;
}

const liveCases: LiveCase[] = [
  {
    name: "a push updates the instrument face and the Trend",
    latest: [() => HttpResponse.json([temperature(26, "2026-11-25T10:42:05Z")])],
    histories: [[temperature(26, "2026-11-25T10:42:05Z")]],
    steps: [
      { shows: ["Receiving live updates", "26.0"] },
      {
        act: (live) => {
          live.push([temperature(26.5, FRESH)]);
        },
        shows: ["26.5", caption("2 measurements", "10:42:05", "10:42:06", "26.0 to 26.5")],
        hides: ["Measured 10:42:05"],
      },
    ],
  },
  {
    name: "a lost connection is reported, then reconnected with backoff",
    latest: [() => HttpResponse.json([temperature(26, FRESH)])],
    steps: [
      { shows: ["Receiving live updates"], hides: ["Live updates lost"] },
      {
        act: (live) => {
          live.refuse(true);
          live.dropAll();
        },
        shows: ["Live updates lost, reconnecting", "26.0"],
      },
      {
        act: (live) => {
          live.refuse(false);
        },
        shows: ["Receiving live updates"],
        hides: ["Live updates lost"],
      },
    ],
  },
  {
    name: "while disconnected: last values kept, Stale by age, Trend Caution mark, reconnect failures reported",
    latest: [() => HttpResponse.json([temperature(26, FRESH)])],
    histories: [[temperature(26, FRESH)]],
    steps: [
      { shows: ["Receiving live updates", "26.0"], hides: ["Stale", "updates stopped"] },
      {
        act: (live) => {
          live.refuse(true);
          live.dropAll();
          vi.setSystemTime(new Date(NOW.getTime() + 5_000));
        },
        shows: [
          "Live updates lost, reconnecting",
          "Can't connect to the server. Showing values from 10:42:06.",
          "Stale",
          "Temperature updates stopped at 10:42:06",
        ],
      },
    ],
  },
  {
    name: "every reconnect back-fills the gap, and a push never loses to an older back-fill",
    latest: [
      () => HttpResponse.json([temperature(26, FRESH)]),
      async () => {
        await delay(BACK_FILL_DELAY_MS); // the push below arrives first
        return HttpResponse.json([temperature(26.8, "2026-11-25T10:42:08Z")]);
      },
    ],
    histories: [
      [temperature(26, FRESH)],
      [
        temperature(26, FRESH),
        temperature(26.4, "2026-11-25T10:42:07Z"), // measured while disconnected
        temperature(26.8, "2026-11-25T10:42:08Z"),
      ],
    ],
    steps: [
      { shows: ["Receiving live updates", "26.0"] },
      {
        act: (live) => {
          live.pushOnConnect([temperature(27.2, "2026-11-25T10:42:09Z")]);
          live.dropAll();
        },
        shows: [
          "Measured 10:42:09",
          caption("4 measurements", "10:42:06", "10:42:09", "26.0 to 27.2"),
        ],
        hides: ["Measured 10:42:08"],
      },
    ],
  },
  {
    name: "a malformed push is reported, never rendered, until good pushes resume",
    latest: [() => HttpResponse.json([temperature(26, FRESH)])],
    steps: [
      { shows: ["Receiving live updates", "26.0"] },
      {
        act: (live) => {
          live.pushRaw(JSON.stringify({ type: "measurements", data: [{ value: "hot" }] }));
        },
        shows: ["Received data the console can't display.", "26.0"],
        hides: ["hot", "NaN"],
      },
      {
        act: (live) => {
          live.push([temperature(26.5, "2026-11-25T10:42:07Z")]);
        },
        shows: ["26.5"],
        hides: ["can't read"],
      },
    ],
  },
  {
    name: "a message type this console doesn't know yet is ignored",
    latest: [() => HttpResponse.json([temperature(26, FRESH)])],
    steps: [
      { shows: ["Receiving live updates", "26.0"] },
      {
        act: (live) => {
          live.pushRaw(JSON.stringify({ type: "event", data: { kind: "relay_switched" } }));
        },
        shows: ["26.0"],
        hides: ["can't read"],
      },
    ],
  },
  {
    name: "a backend that never accepts the connection is reported as unreachable",
    latest: [() => HttpResponse.json([temperature(26, FRESH)])],
    refused: true,
    steps: [
      {
        shows: ["Connecting to the server", "Can't connect to the server."],
        hides: ["Receiving live updates"],
      },
    ],
  },
];

// inOrder answers successive history requests with each list in turn, then
// keeps repeating the last.
function inOrder(histories: object[][]): HttpResponseResolver {
  let call = 0;
  return () => {
    const answer = nthOrLast(histories, call) ?? [];
    call++;
    return HttpResponse.json(answer);
  };
}

describe("live updates", () => {
  it.each(liveCases)("$name", async ({ latest, histories = [[]], refused = false, steps }) => {
    startAt();
    serveInOrder(latest, inOrder(histories));
    const live = serveLive();
    live.refuse(refused);

    renderConsole();

    for (const { act, shows, hides = [], transient = false } of steps) {
      act?.(live);
      await expectScreen(byTextOrLabel, shows, hides, transient);
    }
  });
});

// MSW's fake WebSocket always opens, so a handshake that never completes is
// simulated with a browser WebSocket that never gets past "connecting".
// ABNORMAL_CLOSURE is the close code a browser reports for a handshake that
// never finished.
const ABNORMAL_CLOSURE = 1006;

class HangingWebSocket extends EventTarget {
  readonly readyState = 0; // CONNECTING, forever
  onopen: (() => void) | null = null;
  onmessage: (() => void) | null = null;
  onclose: ((event: CloseEvent) => void) | null = null;
  close() {
    this.onclose?.(new CloseEvent("close", { code: ABNORMAL_CLOSURE }));
  }
}

describe("live connection time limit", () => {
  it("a handshake that never completes counts as an unreachable backend", async () => {
    startAt();
    serveInOrder([() => HttpResponse.json([temperature(26, FRESH)])]);
    vi.stubGlobal("WebSocket", HangingWebSocket);

    renderConsole();

    await expectScreen(
      byTextOrLabel,
      ["Connecting to the server", "Can't connect to the server."],
      [],
    );
  });

  // The Trend's 10-minute back-fill is the one large answer: it gets more
  // time than a quick request. (A download cut off by its limit is covered in
  // api/measurements.test.ts.)
  it.each([
    {
      name: "a history slower than a quick request still fills the Trend",
      history: async () => {
        await delay(2 * REQUEST_TIMEOUT_MS);
        return HttpResponse.json([temperature(25, "2026-11-25T10:42:01Z"), temperature(26, FRESH)]);
      },
      shows: [caption("2 measurements", "10:42:01", "10:42:06", "25.0 to 26.0")],
      hides: ["Couldn't load the last 10 minutes"],
    },
  ])("$name", async ({ history, shows, hides }) => {
    startAt();
    serveInOrder([() => HttpResponse.json([temperature(26, FRESH)])], history);
    serveLive();

    renderConsole();

    await expectScreen(byTextOrLabel, shows, hides);
  });
});
