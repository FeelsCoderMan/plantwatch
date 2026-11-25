import { fireEvent, screen } from "@testing-library/react";
import { http, HttpResponse, type HttpResponseResolver } from "msw";
import { FRESH } from "@/test/constants";
import { serveLive, type LiveServer } from "@/test/live";
import {
  byText,
  expectScreen,
  nthOrLast,
  renderApp,
  serveInOrder,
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
  perms: ["read:sensor", "read:device_status", "write:relay"],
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
      { shows: ["Plant console", "Username", "Password", "Sign in"], hides: ["26.0", "Sign out"] },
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
    serveSession(me, login);
    const live = serveLive();

    renderApp();

    for (const { act, shows, hides = [] } of steps) {
      await act?.(live);
      await expectScreen(byText, shows, hides);
    }
  });
});

// serveSession fakes the session endpoints: /me answers in order (the last
// repeats), login answers with `login`, logout always succeeds.
function serveSession(me: HttpResponseResolver[], login: HttpResponseResolver = signedIn) {
  let call = 0;
  server.use(
    http.get("/api/auth/me", (info) => {
      const answer = nthOrLast(me, call) ?? signedOut;
      call++;
      return answer(info);
    }),
    http.post("/api/auth/login", login),
    http.post("/api/auth/logout", () => new HttpResponse(null, { status: 204 })),
  );
}
