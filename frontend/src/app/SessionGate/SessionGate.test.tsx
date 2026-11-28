import { fireEvent, screen, waitFor } from "@testing-library/react";
import { http, HttpResponse, type HttpResponseResolver } from "msw";
import { LIVE_CAPABILITIES } from "@/live/constants";
import { FRESH, NOW } from "@/test/constants";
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

// Signing in and out, and what the console does when a session ends. The
// backend's session endpoints are faked at the network with MSW.
type Step = {
  act?: (live: LiveServer) => void | Promise<void>;
  shows: string[];
  hides?: string[];
};

type SessionCase = {
  name: string;
  me: HttpResponseResolver[]; // /api/auth/me answers, in order; the last repeats
  login?: HttpResponseResolver;
  latest?: HttpResponseResolver[]; // the back-fill's latest values, in order
  steps: Step[];
};

const OPERATOR = {
  username: "operator",
  perms: ["read:sensor", "read:device_status", "read:relay", "read:events", "write:relay"],
  expires_at: "2026-11-25T18:42:07Z",
};

const signedIn: HttpResponseResolver = () => HttpResponse.json(OPERATOR);
const signedOut: HttpResponseResolver = () => new HttpResponse(null, { status: 401 });
const latestValue: HttpResponseResolver = () => HttpResponse.json([temperature(26, FRESH)]);

// signIn fills in the form and submits it.
async function signIn(username: string, password: string) {
  fireEvent.change(await screen.findByLabelText("Username"), { target: { value: username } });
  fireEvent.change(screen.getByLabelText("Password"), { target: { value: password } });
  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
}

const sessionCases: SessionCase[] = [
  {
    name: "without a session, the sign-in screen and nothing else",
    me: [signedOut],
    steps: [
      { shows: ["Control Room", "Username", "Password", "Sign in"], hides: ["26.0", "Sign out"] },
    ],
  },
  {
    name: "with a session, the console and who is signed in",
    me: [signedIn],
    steps: [{ shows: ["operator", "Sign out", "26.0"], hides: ["Password"] }],
  },
  {
    name: "a server out of reach when the page opens is said on the sign-in screen",
    me: [() => HttpResponse.error()],
    steps: [{ shows: ["Can't connect to the server.", "Sign in"], hides: ["Sign out"] }],
  },
  {
    name: "a refused sign-in says only that the username or password is wrong",
    me: [signedOut],
    login: () => new HttpResponse(null, { status: 401 }),
    steps: [
      {
        act: () => signIn("operator", "guess"),
        shows: ["Wrong username or password."],
        hides: ["Sign out", "26.0"],
      },
    ],
  },
  {
    name: "a sign-in that can't reach the server says so",
    me: [signedOut],
    login: () => HttpResponse.error(),
    steps: [
      {
        act: () => signIn("operator", "op-pass"),
        shows: ["Can't connect to the server."],
        hides: ["Wrong username or password.", "Sign out"],
      },
    ],
  },
  {
    name: "signing in opens the console",
    me: [signedOut],
    login: signedIn,
    steps: [
      {
        act: () => signIn("operator", "op-pass"),
        shows: ["operator", "Sign out", "26.0"],
        hides: ["Password"],
      },
    ],
  },
  {
    name: "signing out returns to the sign-in screen",
    me: [signedIn],
    steps: [
      { shows: ["Sign out"] },
      {
        act: () => {
          fireEvent.click(screen.getByRole("button", { name: "Sign out" }));
        },
        shows: ["Sign in", "Username"],
        hides: ["Sign out", "Your session has ended"],
      },
    ],
  },
  {
    name: "a back-fill refused for the session ends it",
    me: [signedIn],
    latest: [() => new HttpResponse(null, { status: 401 })],
    steps: [{ shows: ["Your session has ended. Sign in again.", "Sign in"], hides: ["Sign out"] }],
  },
  {
    name: "the live connection closed for an expired session ends it",
    me: [signedIn],
    steps: [
      { shows: ["Sign out", "26.0"] },
      {
        act: (live) => {
          live.expireSessions();
        },
        shows: ["Your session has ended. Sign in again.", "Sign in"],
        hides: ["Sign out"],
      },
    ],
  },
  {
    name: "a reconnect refused after every live Capability was revoked stops live updates, plainly",
    me: [
      signedIn,
      () =>
        HttpResponse.json({
          ...OPERATOR,
          perms: OPERATOR.perms.filter(isNotLiveRead),
        }),
    ],
    steps: [
      { shows: ["Sign out", "26.0"] },
      {
        act: (live) => {
          live.refuse(true);
          live.dropAll();
        },
        shows: ["Your account can't see live updates."],
        hides: ["Your session has ended"],
      },
    ],
  },
  {
    name: "a reconnect refused while one live Capability remains keeps reconnecting",
    me: [
      signedIn,
      () =>
        HttpResponse.json({
          ...OPERATOR,
          perms: OPERATOR.perms.filter((p) => p !== "read:events"),
        }),
    ],
    steps: [
      { shows: ["Sign out", "26.0"] },
      {
        act: (live) => {
          live.refuse(true);
          live.dropAll();
        },
        shows: ["Live updates lost, reconnecting"],
        hides: ["Your account can't see live updates.", "Your session has ended"],
      },
    ],
  },
  {
    name: "a session that expired while disconnected ends at the next reconnect",
    me: [signedIn, signedIn, signedOut],
    steps: [
      { shows: ["Sign out", "26.0"] },
      {
        act: (live) => {
          live.refuse(true);
          live.dropAll();
        },
        shows: ["Your session has ended. Sign in again."],
        hides: ["Sign out"],
      },
    ],
  },
];

describe("sessions", () => {
  it.each(sessionCases)("$name", async ({ me, login, latest = [latestValue], steps }) => {
    startAt();
    serveInOrder(latest);
    serveSession(me, login ?? signedIn);
    const live = serveLive();

    renderApp();

    for (const { act, shows, hides = [] } of steps) {
      await act?.(live);
      await expectScreen(byText, shows, hides);
    }
  });

  // A token issued before read:fan_speed and write:fan_speed left the catalog still names them.
  it("a session naming a Capability the catalog no longer has keeps what it holds", async () => {
    startAt();
    serveInOrder([latestValue]);
    server.use(
      http.get("/api/relays", () =>
        HttpResponse.json(channels([false, false, false, false, false, false, false, false])),
      ),
      http.get("/api/fan-control", () => HttpResponse.json(fanControl({ mode: "manual" }))),
    );
    serveSession([
      () =>
        HttpResponse.json({
          ...OPERATOR,
          perms: [...OPERATOR.perms, "read:fan_speed", "write:fan_speed"],
        }),
    ]);
    serveLive();

    renderApp();

    await expectScreen(byText, ["operator", "Sign out", "26.0"], ["Sign in"]);
    expect(await screen.findAllByRole("button", { name: "Turn on" })).toHaveLength(8); // write:relay still held
  });
});

// Keeping a session: access tokens last minutes, so the console
// refreshes them itself: ahead of time, and once on a 401. Only a refused
// refresh ends the session; an unreachable identity service never does.
describe("keeping the session", () => {
  const READS = [
    "read:sensor",
    "read:relay",
    "read:thermocouple",
    "read:events",
    "read:device_status",
  ];
  const SOON = new Date(NOW.getTime() + 300).toISOString(); // refreshed after 240 ms (80%)
  const unreachable: HttpResponseResolver = () => new HttpResponse(null, { status: 502 });
  const unauthorized: HttpResponseResolver = () => new HttpResponse(null, { status: 401 });

  it.each([
    {
      name: "a 401 refreshes once and retries the request",
      me: sessionAs("operator", READS),
      refresh: [sessionAs("operator", READS)],
      latest: [unauthorized, latestValue],
      shows: ["26.0"],
      hides: ["Sign in", "Your session has ended"],
      wantRefreshes: 1,
    },
    {
      name: "a refused refresh ends the session",
      me: sessionAs("operator", READS),
      refresh: [unauthorized],
      latest: [unauthorized],
      shows: ["Your session has ended. Sign in again."],
      hides: ["26.0"],
      wantRefreshes: 1,
    },
    {
      name: "an unreachable identity service keeps the session, and the refresh is tried again",
      me: sessionAs("operator", READS, SOON),
      refresh: [unreachable, unreachable, sessionAs("operator", READS)],
      latest: [latestValue],
      shows: ["26.0"],
      hides: ["Sign in", "Your session has ended"],
      wantRefreshes: 3,
    },
    {
      name: "losing every read the live stream carries stops it with a plain message",
      me: sessionAs("operator", READS, SOON),
      refresh: [sessionAs("operator", READS.filter(isNotLiveRead))],
      latest: [latestValue],
      shows: ["Your account can't see live updates."],
      hides: ["Sign in", "Receiving live updates"],
      wantRefreshes: 1,
    },
    {
      name: "losing one read the live stream carries keeps it live",
      me: sessionAs("operator", READS, SOON),
      refresh: [
        sessionAs(
          "operator",
          READS.filter((p) => p !== "read:relay"),
        ),
      ],
      latest: [latestValue],
      shows: ["Receiving live updates"],
      hides: ["Sign in", "Your account can't see live updates."],
      wantRefreshes: 1,
    },
  ])("$name", async ({ me, refresh, latest, shows, hides, wantRefreshes }) => {
    startAt();
    serveInOrder(latest);
    const refreshes = serveSession([me], me, refresh);
    serveLive();

    renderApp();

    await expectScreen(byText, shows, hides);
    expect(refreshes()).toBe(wantRefreshes);
  });

  it("refreshes before the access token expires, and new perms change what is shown", async () => {
    startAt();
    serveInOrder([latestValue]);
    server.use(
      http.get("/api/relays", () =>
        HttpResponse.json(channels([false, false, false, false, false, false, false, false])),
      ),
      http.get("/api/fan-control", () => HttpResponse.json(fanControl({ mode: "manual" }))),
    );
    const refreshes = serveSession(
      [sessionAs("operator", [...READS, "write:relay"], SOON)],
      undefined,
      [
        sessionAs("operator", READS), // write:relay revoked
      ],
    );
    const live = serveLive();
    renderApp();
    await expectScreen(byText, ["Turn on", "26.0"], [], true); // before the refresh: write:relay held

    await waitFor(() => {
      expect(screen.queryAllByRole("button", { name: "Turn on" })).toHaveLength(0); // the refresh dropped it
    });

    await expectScreen(
      byText,
      ["26.0", "Receiving live updates"],
      ["Sign in", "Live updates lost"],
    );
    expect(refreshes()).toBe(1);
    expect(live.connections()).toBe(2); // reconnected with the new access token, quietly
  });

  it("a live session closed as expired is refreshed and reconnected", async () => {
    startAt();
    serveInOrder([latestValue]);
    const refreshes = serveSession([sessionAs("operator", READS)], undefined, [
      sessionAs("operator", READS),
    ]);
    const live = serveLive();
    renderApp();
    await expectScreen(byText, ["Receiving live updates"], []);

    live.expireSessions();

    await expectScreen(byText, ["Receiving live updates", "26.0"], ["Your session has ended"]);
    expect(refreshes()).toBe(1);
  });
});

// isNotLiveRead reports whether perm is none of the Capabilities the live stream carries.
function isNotLiveRead(perm: string): boolean {
  return !LIVE_CAPABILITIES.some((c) => c === perm);
}
