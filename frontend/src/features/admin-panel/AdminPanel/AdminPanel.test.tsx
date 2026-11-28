import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { FRESH, VIEWER_PERMS } from "@/test/constants";
import {
  ADMIN_PERMS,
  ALL_READS,
  serveIdentity,
  user,
  type FakeIdentity,
  type FakeUser,
  writes,
} from "@/test/identity";
import { serveLive } from "@/test/live";
import { server } from "@/test/server";
import {
  renderApp,
  serveInOrder,
  serveSession,
  sessionAs,
  startAt,
  temperature,
} from "@/test/panel";

const ADMIN = "admin";
const SEEN_BY_ALL = [
  user(ADMIN, ADMIN_PERMS, { version: 12 }),
  user("auditor", [...ALL_READS, "read:users"]),
  user("viewer", ALL_READS),
  user("leaver", ["read:sensor"], { active: false }),
];

// startAs signs in as username with perms, with identity holding users.
function startAs(username: string, perms: string[], users: FakeUser[] = SEEN_BY_ALL) {
  startAt();
  serveInOrder([() => HttpResponse.json([temperature(26, FRESH)])]);
  serveSession([sessionAs(username, perms)]);
  serveLive();
  return serveIdentity(username, users);
}

async function openAdminPanel() {
  fireEvent.click(await screen.findByRole("tab", { name: "Admin panel" }));
  return screen.findByRole("table", { name: "Who may do what" });
}

describe("Admin panel: who sees it", () => {
  it("isn't there without read:users", async () => {
    startAs("viewer", VIEWER_PERMS);

    renderApp();

    await screen.findByRole("tab", { name: "Events" });
    expect(screen.queryByRole("tab", { name: "Admin panel" })).not.toBeInTheDocument();
  });

  it("asks for users only when opened, then shows one row each", async () => {
    const identity = startAs("auditor", [...ALL_READS, "read:users"]);
    renderApp();
    await screen.findByRole("tab", { name: "Admin panel" });
    expect(identity.reads()).toBe(0);

    const board = await openAdminPanel();

    expect(
      within(board)
        .getAllByRole("rowheader")
        .map((h) => h.textContent),
    ).toEqual(["admin", "auditor (you)", "leaver Deactivated", "viewer"]);
    expect(identity.reads()).toBe(1);
  });
});

function square(username: string, label: string): HTMLInputElement {
  return screen.getByRole("checkbox", { name: `${username}: ${label}` });
}

describe("Admin panel: who may change it", () => {
  it("is read-only with read:users alone", async () => {
    startAs("auditor", [...ALL_READS, "read:users"]);
    renderApp();

    await openAdminPanel();

    expect(screen.getAllByRole("checkbox").every((c) => (c as HTMLInputElement).disabled)).toBe(
      true,
    );
    expect(square("viewer", "See sensor readings")).toBeChecked();
    expect(square("viewer", "Switch relays")).not.toBeChecked();
    expect(screen.queryByRole("button", { name: "Add user" })).not.toBeInTheDocument();
  });

  it("lets write:users change every square but their own Manage users, and says why", async () => {
    startAs(ADMIN, ADMIN_PERMS);
    renderApp();

    await openAdminPanel();

    expect(square("viewer", "Switch relays")).toBeEnabled();
    expect(square(ADMIN, "Switch relays")).toBeEnabled();
    const own = square(ADMIN, "Manage users and their capabilities");
    expect(own).toBeDisabled();
    expect(own).toHaveAccessibleDescription("You can't remove your own Manage users.");
    expect(screen.getByRole("button", { name: "Add user" })).toBeInTheDocument();
  });
});

// saveBar is the Save bar, if there are unsaved changes; bar is the one that must be there.
function saveBar() {
  return screen.queryByRole("region", { name: "Unsaved changes" });
}

function bar(): HTMLElement {
  return screen.getByRole("region", { name: "Unsaved changes" });
}

describe("Admin panel: staging changes and saving them", () => {
  it("stages a click until Save, and a second click takes it back", async () => {
    startAs(ADMIN, ADMIN_PERMS);
    renderApp();
    await openAdminPanel();

    fireEvent.click(square("viewer", "Switch relays"));

    expect(square("viewer", "Switch relays")).toBeChecked();
    expect(square("viewer", "Switch relays")).toHaveAccessibleDescription("Not saved yet.");
    expect(within(bar()).getByText("1 unsaved change")).toBeInTheDocument();

    fireEvent.click(square("viewer", "Switch relays"));

    expect(square("viewer", "Switch relays")).not.toBeChecked();
    expect(saveBar()).not.toBeInTheDocument();
  });

  it("saves one PUT per changed user, with their whole set and the version it began from", async () => {
    const identity = startAs(ADMIN, ADMIN_PERMS);
    renderApp();
    await openAdminPanel();
    fireEvent.click(square("viewer", "Switch relays"));
    fireEvent.click(square("viewer", "See sensor readings"));
    fireEvent.click(square("auditor", "See users and their capabilities"));
    expect(within(bar()).getByText("3 unsaved changes")).toBeInTheDocument();

    fireEvent.click(within(bar()).getByRole("button", { name: "Save changes" }));

    await waitFor(() => {
      expect(saveBar()).not.toBeInTheDocument();
    });
    expect(identity.sent.map((s) => [s.path, s.body])).toEqual([
      ["/api/users/auditor/capabilities", { capabilities: ALL_READS, version: 1 }],
      [
        "/api/users/viewer/capabilities",
        { capabilities: [...ALL_READS.slice(1), "write:relay"], version: 1 },
      ],
    ]);
    expect(square("viewer", "Switch relays")).toBeChecked();
    expect(square("viewer", "Switch relays")).not.toHaveAccessibleDescription();
    expect(identity.reads()).toBe(2); // read again after saving
  });

  it("sends nothing for a user whose squares were clicked back", async () => {
    const identity = startAs(ADMIN, ADMIN_PERMS);
    renderApp();
    await openAdminPanel();
    fireEvent.click(square("viewer", "Switch relays"));
    fireEvent.click(square("viewer", "Switch relays"));
    fireEvent.click(square("auditor", "Switch relays"));

    fireEvent.click(within(bar()).getByRole("button", { name: "Save changes" }));

    await waitFor(() => {
      expect(saveBar()).not.toBeInTheDocument();
    });
    expect(writes(identity)).toEqual(["PUT /api/users/auditor/capabilities"]);
  });

  it("shows a saved user as saved even when reading the users again fails", async () => {
    startAs(ADMIN, ADMIN_PERMS);
    renderApp();
    await openAdminPanel();
    server.use(http.get("/api/users", () => new HttpResponse(null, { status: 500 })));
    fireEvent.click(square("viewer", "Switch relays"));

    fireEvent.click(within(bar()).getByRole("button", { name: "Save changes" }));

    await screen.findByText("The server ran into a problem. Try again shortly.");
    expect(square("viewer", "Switch relays")).not.toHaveAccessibleDescription();
    expect(saveBar()).not.toBeInTheDocument();
  });

  it("keeps a user whose save failed staged, with the reason on their row", async () => {
    startAs(ADMIN, ADMIN_PERMS);
    server.use(
      http.put("/api/users/auditor/capabilities", () => new HttpResponse(null, { status: 500 })),
    );
    renderApp();
    await openAdminPanel();
    fireEvent.click(square("viewer", "Switch relays"));
    fireEvent.click(square("auditor", "Switch relays"));

    fireEvent.click(within(bar()).getByRole("button", { name: "Save changes" }));

    await within(rowOf("auditor")).findByText("The server ran into a problem. Try again shortly.");
    expect(square("viewer", "Switch relays")).not.toHaveAccessibleDescription();
    expect(square("auditor", "Switch relays")).toHaveAccessibleDescription("Not saved yet.");
    expect(within(bar()).getByText("1 unsaved change")).toBeInTheDocument();
  });

  it("says your own guard plainly when identity refuses it", async () => {
    startAs(ADMIN, ADMIN_PERMS);
    server.use(
      http.put("/api/users/viewer/capabilities", () =>
        HttpResponse.json({ error_code: "last_user_manager" }, { status: 409 }),
      ),
    );
    renderApp();
    await openAdminPanel();
    fireEvent.click(square("viewer", "Switch relays"));

    fireEvent.click(within(bar()).getByRole("button", { name: "Save changes" }));

    await within(rowOf("viewer")).findByText(
      "The last user who can manage users keeps Manage users.",
    );
  });

  it("discards every staged change", async () => {
    startAs(ADMIN, ADMIN_PERMS);
    renderApp();
    await openAdminPanel();
    fireEvent.click(square("viewer", "Switch relays"));

    fireEvent.click(within(bar()).getByRole("button", { name: "Discard" }));

    expect(square("viewer", "Switch relays")).not.toBeChecked();
    expect(saveBar()).not.toBeInTheDocument();
  });

  it.each([
    ["Keep editing", "Admin panel", true],
    ["Discard", "Events", false],
  ])("asks before leaving the tab with unsaved changes: %s", async (answer, open, kept) => {
    startAs(ADMIN, ADMIN_PERMS);
    server.use(http.get("/api/events", () => HttpResponse.json([])));
    renderApp();
    await openAdminPanel();
    fireEvent.click(square("viewer", "Switch relays"));

    fireEvent.click(screen.getByRole("tab", { name: "Events" }));
    const question = await screen.findByRole("alertdialog", { name: "Discard 1 unsaved change?" });
    fireEvent.click(within(question).getByRole("button", { name: answer }));

    expect(screen.getByRole("tab", { name: open })).toHaveAttribute("aria-selected", "true");
    expect(saveBar() !== null).toBe(kept);
  });
});

function rowOf(username: string): HTMLElement {
  const header = screen
    .getAllByRole("rowheader")
    .find((h) => h.querySelector("button")?.textContent === username);
  const row = header?.closest("tr");
  if (!row) {
    throw new Error(`no row for ${username}`);
  }
  return row;
}

// someoneElseChanges changes username behind the console's back: a new set
// and version, and the history line saying who did it.
function someoneElseChanges(
  identity: FakeIdentity,
  username: string,
  capabilities: string[],
  by = "admin2",
) {
  const before = identity.users.get(username);
  if (!before) {
    throw new Error(`no user ${username}`);
  }
  identity.users.set(username, { ...before, capabilities, version: before.version + 1 });
  identity.history.set(username, [
    { at: "2026-11-25T10:40:00.000000Z", kind: "granted", by, capability: capabilities[0] ?? null },
  ]);
}

async function saveAndBeAsked(name: string) {
  fireEvent.click(within(bar()).getByRole("button", { name: "Save changes" }));
  return screen.findByRole("alertdialog", { name: `${name} was changed while you were editing` });
}

describe("Admin panel: someone else changed a user meanwhile", () => {
  it("asks, showing their set and mine, with Keep their changes first", async () => {
    const identity = startAs(ADMIN, ADMIN_PERMS);
    renderApp();
    await openAdminPanel();
    fireEvent.click(square("viewer", "Switch relays"));
    someoneElseChanges(identity, "viewer", ["read:sensor"]);

    const question = await saveAndBeAsked("viewer");

    const said = within(question)
      .getAllByRole("paragraph")
      .map((p) => p.textContent);
    expect(said).toEqual([
      "admin2 changed it at 10:40:00. It is now:",
      "See sensor readings",
      "Your changes:",
      "See sensor readings, See relay states, See thermocouple readings, See the event log, See device status, Switch relays",
      "Save your changes over theirs?",
    ]);
    expect(within(question).getByRole("button", { name: "Keep their changes" })).toHaveFocus();
  });

  it("Save my changes sends my set again, based on their version", async () => {
    const identity = startAs(ADMIN, ADMIN_PERMS);
    renderApp();
    await openAdminPanel();
    fireEvent.click(square("viewer", "Switch relays"));
    someoneElseChanges(identity, "viewer", ["read:sensor"]);
    const question = await saveAndBeAsked("viewer");

    fireEvent.click(within(question).getByRole("button", { name: "Save my changes" }));

    await waitFor(() => {
      expect(square("viewer", "Switch relays")).not.toHaveAccessibleDescription();
    });
    expect(identity.sent.at(-1)?.body).toEqual({
      capabilities: [...ALL_READS, "write:relay"],
      version: 2,
    });
    expect(square("viewer", "Switch relays")).toBeChecked();
  });

  it("Keep their changes drops mine and shows theirs", async () => {
    const identity = startAs(ADMIN, ADMIN_PERMS);
    renderApp();
    await openAdminPanel();
    fireEvent.click(square("viewer", "Switch relays"));
    someoneElseChanges(identity, "viewer", ["read:sensor"]);
    const question = await saveAndBeAsked("viewer");

    fireEvent.click(within(question).getByRole("button", { name: "Keep their changes" }));

    await waitFor(() => {
      expect(square("viewer", "See relay states")).not.toBeChecked();
    });
    expect(square("viewer", "Switch relays")).not.toBeChecked();
    expect(saveBar()).not.toBeInTheDocument();
  });

  it("Esc goes back with my changes still staged", async () => {
    const identity = startAs(ADMIN, ADMIN_PERMS);
    renderApp();
    await openAdminPanel();
    fireEvent.click(square("viewer", "Switch relays"));
    someoneElseChanges(identity, "viewer", ["read:sensor"]);
    const question = await saveAndBeAsked("viewer");

    fireEvent.keyDown(question, { key: "Escape" });

    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(square("viewer", "Switch relays")).toHaveAccessibleDescription("Not saved yet.");
  });

  it("still asks after a reload: staged changes keep the version they began from", async () => {
    const identity = startAs(ADMIN, ADMIN_PERMS);
    renderApp();
    await openAdminPanel();
    fireEvent.click(square("viewer", "Switch relays"));
    someoneElseChanges(identity, "viewer", ["read:sensor"]);
    fireEvent.click(screen.getByRole("button", { name: "auditor" })); // opening a dialog reads users again
    fireEvent.keyDown(await screen.findByRole("dialog", { name: "User: auditor" }), {
      key: "Escape",
    });
    await waitFor(() => {
      expect(square("viewer", "See relay states")).toHaveAccessibleDescription("Not saved yet.");
    });

    await saveAndBeAsked("viewer");
  });

  it("still asks when more is staged for that user after a reload", async () => {
    const identity = startAs(ADMIN, ADMIN_PERMS);
    renderApp();
    await openAdminPanel();
    fireEvent.click(square("viewer", "Switch relays"));
    someoneElseChanges(identity, "viewer", ["read:sensor"]);
    fireEvent.click(screen.getByRole("button", { name: "auditor" }));
    fireEvent.keyDown(await screen.findByRole("dialog", { name: "User: auditor" }), {
      key: "Escape",
    });
    await waitFor(() => {
      expect(square("viewer", "See relay states")).toHaveAccessibleDescription("Not saved yet.");
    });
    fireEvent.click(square("viewer", "Reset devices"));

    await saveAndBeAsked("viewer");
  });

  it("asks once per user, in board order", async () => {
    const identity = startAs(ADMIN, ADMIN_PERMS);
    renderApp();
    await openAdminPanel();
    fireEvent.click(square("viewer", "Switch relays"));
    fireEvent.click(square("auditor", "Switch relays"));
    someoneElseChanges(identity, "viewer", ["read:sensor"]);
    someoneElseChanges(identity, "auditor", ["read:relay"]);

    const first = await saveAndBeAsked("auditor");
    fireEvent.click(within(first).getByRole("button", { name: "Keep their changes" }));
    const second = await screen.findByRole("alertdialog", {
      name: "viewer was changed while you were editing",
    });
    fireEvent.click(within(second).getByRole("button", { name: "Save my changes" }));

    await waitFor(() => {
      expect(saveBar()).not.toBeInTheDocument();
    });
    expect(square("auditor", "Switch relays")).not.toBeChecked();
    expect(square("viewer", "Switch relays")).toBeChecked();
  });
});

async function openAddUser() {
  await openAdminPanel();
  fireEvent.click(screen.getByRole("button", { name: "Add user" }));
  return screen.findByRole("dialog", { name: "Add user" });
}

function fillStepOne(dialog: HTMLElement, username: string, password: string) {
  fireEvent.change(within(dialog).getByLabelText("Username"), { target: { value: username } });
  fireEvent.change(within(dialog).getByLabelText("Password"), { target: { value: password } });
  fireEvent.click(within(dialog).getByRole("button", { name: "Create user" }));
}

describe("Admin panel: Add user, in two steps", () => {
  it("creates the user holding nothing, then saves the capabilities chosen", async () => {
    const identity = startAs(ADMIN, ADMIN_PERMS);
    renderApp();
    const dialog = await openAddUser();
    expect(within(dialog).getByText(/At least 8 characters/)).toBeInTheDocument();

    fillStepOne(dialog, "newcomer", "plum-tractor-41");
    const step2 = await screen.findByRole("dialog", { name: "Capabilities for newcomer" });
    expect(
      within(step2)
        .getAllByRole("checkbox")
        .some((c) => (c as HTMLInputElement).checked),
    ).toBe(false);
    fireEvent.click(within(step2).getByRole("button", { name: "Operator" }));
    expect(writes(identity)).toEqual(["POST /api/users"]); // a preset only fills the boxes
    fireEvent.click(within(step2).getByRole("checkbox", { name: "Reset devices" }));
    fireEvent.click(within(step2).getByRole("button", { name: "Save capabilities" }));

    await waitFor(() => {
      expect(square("newcomer", "Switch relays")).not.toHaveAccessibleDescription();
    });
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(identity.sent.map((s) => s.body)).toEqual([
      { username: "newcomer", password: "plum-tractor-41" },
      {
        capabilities: [
          "read:sensor",
          "read:relay",
          "read:thermocouple",
          "read:events",
          "read:device_status",
          "write:relay",
          "write:thresholds",
        ], // Operator without Reset devices
        version: 0,
      },
    ]);
    expect(square("newcomer", "Switch relays")).toBeChecked();
    expect(square("newcomer", "Reset devices")).not.toBeChecked();
  });

  it("shows or hides the password as typed", async () => {
    startAs(ADMIN, ADMIN_PERMS);
    renderApp();
    const dialog = await openAddUser();
    const password = within(dialog).getByLabelText("Password");
    expect(password).toHaveAttribute("type", "password");

    fireEvent.click(within(dialog).getByRole("checkbox", { name: "Show password" }));

    expect(password).toHaveAttribute("type", "text");
  });

  it("says each refused rule by its field, and stays on step 1", async () => {
    startAs(ADMIN, ADMIN_PERMS);
    server.use(
      http.post("/api/users", () =>
        HttpResponse.json(
          [
            { field: "password", error_code: "password_too_short" },
            { field: "password", error_code: "password_entirely_numeric" },
          ],
          { status: 400 },
        ),
      ),
    );
    renderApp();
    const dialog = await openAddUser();

    fillStepOne(dialog, "newcomer", "1234");

    await within(dialog).findByText("Use at least 8 characters.");
    expect(within(dialog).getByText("Use more than numbers.")).toBeInTheDocument();
    expect(within(dialog).getByLabelText("Password")).toHaveAccessibleDescription(
      "Use at least 8 characters. Use more than numbers.",
    );
  });

  it("says a taken username by the username", async () => {
    startAs(ADMIN, ADMIN_PERMS);
    renderApp();
    const dialog = await openAddUser();

    fillStepOne(dialog, "viewer", "plum-tractor-41");

    await within(dialog).findByText("Someone already has this username.");
    expect(within(dialog).getByLabelText("Username")).toHaveAccessibleDescription(
      "Someone already has this username.",
    );
  });

  it("Not now after step 1 leaves the new user on the board holding nothing", async () => {
    const identity = startAs(ADMIN, ADMIN_PERMS);
    renderApp();
    const dialog = await openAddUser();
    fillStepOne(dialog, "newcomer", "plum-tractor-41");
    const step2 = await screen.findByRole("dialog", { name: "Capabilities for newcomer" });

    fireEvent.click(within(step2).getByRole("button", { name: "Not now" }));

    await waitFor(() => {
      expect(screen.getAllByRole("checkbox", { name: /^newcomer: / })).toHaveLength(10);
    });
    expect(
      screen
        .getAllByRole("checkbox", { name: /^newcomer: / })
        .some((c) => (c as HTMLInputElement).checked),
    ).toBe(false);
    expect(writes(identity)).toEqual(["POST /api/users"]);
  });
});

async function openUser(username: string) {
  await openAdminPanel();
  fireEvent.click(screen.getByRole("button", { name: username }));
  return screen.findByRole("dialog", { name: `User: ${username}` });
}

function entry(at: string, kind: string, by: string | null, capability: string | null = null) {
  return { at, kind, by, capability };
}

describe("Admin panel: a user's dialog", () => {
  it("tells their history in sentences, newest first, one save as one sentence", async () => {
    const identity = startAs("auditor", [...ALL_READS, "read:users"]);
    identity.history.set("viewer", [
      entry("2026-11-25T10:41:00.000000Z", "reactivated", ADMIN),
      entry("2026-11-25T10:40:00.000000Z", "deactivated", ADMIN),
      entry("2026-11-25T10:39:00.000000Z", "password_reset", ADMIN),
      entry("2026-11-25T10:38:00.000000Z", "revoked", ADMIN, "write:thresholds"),
      entry("2026-11-25T10:37:00.123456Z", "granted", ADMIN, "read:sensor"),
      entry("2026-11-25T10:37:00.123456Z", "granted", ADMIN, "read:relay"),
      entry("2026-11-25T10:37:00.123456Z", "granted", ADMIN, "write:relay"),
      entry("2026-11-25T10:36:00.000000Z", "renamed", ADMIN),
      entry("2026-11-25T10:35:00.000000Z", "granted", null, "read:events"),
      entry("2026-11-25T10:35:00.000000Z", "created", null),
    ]);
    renderApp();

    const dialog = await openUser("viewer");

    const lines = await within(dialog).findAllByRole("listitem");
    expect(lines.map((l) => l.textContent)).toEqual([
      "2026-11-25 10:41:00admin reactivated this account",
      "2026-11-25 10:40:00admin deactivated this account",
      "2026-11-25 10:39:00admin reset the password",
      "2026-11-25 10:38:00admin revoked Change Fan control settings",
      "2026-11-25 10:37:00admin granted See sensor readings, See relay states and Switch relays",
      "2026-11-25 10:36:00An account change this console doesn't recognise",
      "2026-11-25 10:35:00Set up at install: granted See the event log",
      "2026-11-25 10:35:00Set up at install: created this account",
    ]);
  });

  it("is read-only with read:users alone", async () => {
    startAs("auditor", [...ALL_READS, "read:users"]);
    renderApp();

    const dialog = await openUser("viewer");

    expect(within(dialog).getByRole("checkbox", { name: "See sensor readings" })).toBeChecked();
    expect(
      within(dialog)
        .getAllByRole("checkbox")
        .every((c) => (c as HTMLInputElement).disabled),
    ).toBe(true);
    expect(within(dialog).queryByRole("button", { name: "Deactivate" })).not.toBeInTheDocument();
    expect(
      within(dialog).queryByRole("button", { name: "Reset password" }),
    ).not.toBeInTheDocument();
  });

  it("shows older history a page at a time", async () => {
    startAs(ADMIN, ADMIN_PERMS);
    const page = Array.from({ length: 50 }, (_, i) =>
      entry(`2026-11-25T10:${String(59 - i).padStart(2, "0")}:00.000000Z`, "password_reset", ADMIN),
    );
    let before: string | null = null;
    server.use(
      http.get("/api/users/viewer/history", ({ request }) => {
        before = new URL(request.url).searchParams.get("before");
        return HttpResponse.json(
          before ? [entry("2026-11-25T09:00:00.000000Z", "created", null)] : page,
        );
      }),
    );
    renderApp();
    const dialog = await openUser("viewer");
    await within(dialog).findAllByRole("listitem");

    fireEvent.click(within(dialog).getByRole("button", { name: "Show older" }));

    await within(dialog).findByText("Set up at install: created this account");
    expect(before).toBe("2026-11-25T10:10:00.000000Z");
    expect(within(dialog).getAllByRole("listitem")).toHaveLength(51);
    expect(within(dialog).queryByRole("button", { name: "Show older" })).not.toBeInTheDocument();
  });

  it("saves this user's checkboxes on their own", async () => {
    const identity = startAs(ADMIN, ADMIN_PERMS);
    renderApp();
    const dialog = await openUser("viewer");

    fireEvent.click(within(dialog).getByRole("checkbox", { name: "Switch relays" }));
    fireEvent.click(within(dialog).getByRole("button", { name: "Save changes" }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
    expect(identity.sent.map((s) => [s.path, s.body])).toEqual([
      [
        "/api/users/viewer/capabilities",
        { capabilities: [...ALL_READS, "write:relay"], version: 1 },
      ],
    ]);
    expect(square("viewer", "Switch relays")).toBeChecked();
  });

  it("resets a password, saying they'll be signed out", async () => {
    const identity = startAs(ADMIN, ADMIN_PERMS);
    renderApp();
    const dialog = await openUser("viewer");
    fireEvent.click(within(dialog).getByRole("button", { name: "Reset password" }));
    expect(
      within(dialog).getByText("viewer will be signed out within 5 minutes."),
    ).toBeInTheDocument();

    fireEvent.change(within(dialog).getByLabelText("New password"), {
      target: { value: "plum-tractor-42" },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "Reset password" }));

    await within(dialog).findByText("Password reset.");
    expect(identity.sent.map((s) => [s.path, s.body])).toEqual([
      ["/api/users/viewer/password", { password: "plum-tractor-42" }],
    ]);
  });

  it("asks before deactivating, focused on Cancel", async () => {
    const identity = startAs(ADMIN, ADMIN_PERMS);
    renderApp();
    const dialog = await openUser("viewer");

    fireEvent.click(within(dialog).getByRole("button", { name: "Deactivate" }));
    const question = await screen.findByRole("alertdialog", { name: "Deactivate viewer?" });
    expect(question).toHaveTextContent(
      "They'll be signed out within 5 minutes and can't sign in until reactivated.",
    );
    expect(within(question).getByRole("button", { name: "Cancel" })).toHaveFocus();
    fireEvent.click(within(question).getByRole("button", { name: "Deactivate" }));

    await within(dialog).findByRole("button", { name: "Reactivate" });
    expect(writes(identity)).toEqual(["POST /api/users/viewer/deactivate"]);
  });

  it("reactivates without asking", async () => {
    const identity = startAs(ADMIN, ADMIN_PERMS);
    renderApp();
    const dialog = await openUser("leaver");

    fireEvent.click(within(dialog).getByRole("button", { name: "Reactivate" }));

    await within(dialog).findByRole("button", { name: "Deactivate" });
    expect(writes(identity)).toEqual(["POST /api/users/leaver/reactivate"]);
  });

  it("won't let you deactivate yourself, and says why", async () => {
    startAs(ADMIN, ADMIN_PERMS);
    renderApp();

    const dialog = await openUser(ADMIN);

    const deactivate = within(dialog).getByRole("button", { name: "Deactivate" });
    expect(deactivate).toBeDisabled();
    expect(deactivate).toHaveAccessibleDescription("You can't deactivate yourself.");
    expect(
      within(dialog).getByRole("checkbox", { name: "Manage users and their capabilities" }),
    ).toBeDisabled();
  });
});

describe("Admin panel: rights taken away since signing in", () => {
  it.each([["seeing users", "get", "/api/users", "Your account can no longer see users."]])(
    "says so plainly when %s is refused",
    async (_what, _method, path, said) => {
      startAs(ADMIN, ADMIN_PERMS);
      server.use(http.get(path, () => new HttpResponse(null, { status: 403 })));
      renderApp();

      fireEvent.click(await screen.findByRole("tab", { name: "Admin panel" }));

      await screen.findByText(said);
    },
  );

  it("says so on the row when managing is refused", async () => {
    startAs(ADMIN, ADMIN_PERMS);
    server.use(
      http.put("/api/users/viewer/capabilities", () => new HttpResponse(null, { status: 403 })),
    );
    renderApp();
    await openAdminPanel();
    fireEvent.click(square("viewer", "Switch relays"));

    fireEvent.click(within(bar()).getByRole("button", { name: "Save changes" }));

    await within(rowOf("viewer")).findByText("Your account can no longer manage users.");
  });
});

describe("Admin panel: below tablet width", () => {
  it("shows each user as a block of what they hold, grouped, opening their dialog", async () => {
    vi.stubGlobal("matchMedia", (query: string) => ({
      matches: query === "(max-width: 40rem)",
      media: query,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
    }));
    startAs(ADMIN, ADMIN_PERMS);
    renderApp();
    fireEvent.click(await screen.findByRole("tab", { name: "Admin panel" }));

    const block = await screen.findByRole("region", { name: "auditor" });

    expect(screen.queryByRole("table")).not.toBeInTheDocument();
    expect(
      within(block)
        .getAllByRole("group")
        .map((g) => g.textContent),
    ).toEqual([
      "SeeSensor, Relays, Thermocouple, Events, Device status",
      "ControlNothing",
      "UsersView users",
    ]);
    fireEvent.click(within(block).getByRole("button", { name: "auditor" }));
    await screen.findByRole("dialog", { name: "User: auditor" });
  });
});

describe("Admin panel: review fixes", () => {
  it("keeps clicks made while a save is under way", async () => {
    startAs(ADMIN, ADMIN_PERMS);
    let release: (value: undefined) => void = () => undefined;
    const held = new Promise<undefined>((resolve) => {
      release = resolve;
    });
    server.use(
      http.put("/api/users/viewer/capabilities", async () => {
        await held;
        return HttpResponse.json(user("viewer", [...ALL_READS, "write:relay"], { version: 2 }));
      }),
    );
    renderApp();
    await openAdminPanel();
    fireEvent.click(square("viewer", "Switch relays"));
    fireEvent.click(within(bar()).getByRole("button", { name: "Save changes" }));

    fireEvent.click(square("auditor", "Switch relays")); // while the save waits
    release(undefined);

    await waitFor(() => {
      expect(square("viewer", "Switch relays")).not.toHaveAccessibleDescription();
    });
    expect(square("auditor", "Switch relays")).toHaveAccessibleDescription("Not saved yet.");
    expect(within(bar()).getByText("1 unsaved change")).toBeInTheDocument();
  });

  it("keeps a second click on the same user made while their save is under way", async () => {
    const identity = startAs(ADMIN, ADMIN_PERMS);
    let release: (value: undefined) => void = () => undefined;
    const held = new Promise<undefined>((resolve) => {
      release = resolve;
    });
    server.use(
      http.put("/api/users/viewer/capabilities", async () => {
        await held;
        const saved = user("viewer", [...ALL_READS, "write:relay"], { version: 2 });
        identity.users.set("viewer", saved); // as identity would have it now
        return HttpResponse.json(saved);
      }),
    );
    renderApp();
    await openAdminPanel();
    fireEvent.click(square("viewer", "Switch relays"));
    fireEvent.click(within(bar()).getByRole("button", { name: "Save changes" }));

    fireEvent.click(square("viewer", "Reset devices")); // while their save waits
    release(undefined);

    await waitFor(() => {
      expect(square("viewer", "Switch relays")).not.toHaveAccessibleDescription();
    });
    expect(square("viewer", "Reset devices")).toHaveAccessibleDescription("Not saved yet.");
    expect(within(bar()).getByText("1 unsaved change")).toBeInTheDocument();

    server.resetHandlers(); // the fake identity again: the next save is based on version 2
    serveIdentity(ADMIN, [user("viewer", [...ALL_READS, "write:relay"], { version: 2 })]);
    fireEvent.click(within(bar()).getByRole("button", { name: "Save changes" }));
    await waitFor(() => {
      expect(saveBar()).not.toBeInTheDocument();
    });
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
  });

  it("names who changed the capabilities, not who last touched the account", async () => {
    const identity = startAs(ADMIN, ADMIN_PERMS);
    renderApp();
    await openAdminPanel();
    fireEvent.click(square("viewer", "Switch relays"));
    someoneElseChanges(identity, "viewer", ["read:sensor"]);
    identity.history.set("viewer", [
      entry("2026-11-25T10:41:00.000000Z", "password_reset", "someone-else"),
      entry("2026-11-25T10:40:00.000000Z", "revoked", "admin2", "read:relay"),
    ]);

    const question = await saveAndBeAsked("viewer");

    expect(question).toHaveTextContent("admin2 changed it at 10:40:00.");
  });

  it("keeps other users' reasons when one user is saved from their dialog", async () => {
    startAs(ADMIN, ADMIN_PERMS);
    server.use(
      http.put("/api/users/auditor/capabilities", () => new HttpResponse(null, { status: 500 })),
    );
    renderApp();
    await openAdminPanel();
    fireEvent.click(square("auditor", "Switch relays"));
    fireEvent.click(within(bar()).getByRole("button", { name: "Save changes" }));
    await within(rowOf("auditor")).findByText("The server ran into a problem. Try again shortly.");

    fireEvent.click(screen.getByRole("button", { name: "viewer" }));
    const dialog = await screen.findByRole("dialog", { name: "User: viewer" });
    fireEvent.click(within(dialog).getByRole("checkbox", { name: "Switch relays" }));
    fireEvent.click(within(dialog).getByRole("button", { name: "Save changes" }));
    await waitFor(() => {
      expect(square("viewer", "Switch relays")).not.toHaveAccessibleDescription();
    });

    expect(
      within(rowOf("auditor")).getByText("The server ran into a problem. Try again shortly."),
    ).toBeInTheDocument();
  });

  it("keeps other users' reasons when another save fails too", async () => {
    startAs(ADMIN, ADMIN_PERMS);
    server.use(
      http.put("/api/users/auditor/capabilities", () => new HttpResponse(null, { status: 500 })),
      http.put("/api/users/viewer/capabilities", () => new HttpResponse(null, { status: 503 })),
    );
    renderApp();
    await openAdminPanel();
    fireEvent.click(square("auditor", "Switch relays"));
    fireEvent.click(within(bar()).getByRole("button", { name: "Save changes" }));
    await within(rowOf("auditor")).findByText("The server ran into a problem. Try again shortly.");

    fireEvent.click(screen.getByRole("button", { name: "viewer" }));
    const dialog = await screen.findByRole("dialog", { name: "User: viewer" });
    fireEvent.click(within(dialog).getByRole("checkbox", { name: "Switch relays" }));
    fireEvent.click(within(dialog).getByRole("button", { name: "Save changes" }));
    await within(rowOf("viewer")).findByText(
      "The server is temporarily unavailable. Try again shortly.",
    );

    expect(
      within(rowOf("auditor")).getByText("The server ran into a problem. Try again shortly."),
    ).toBeInTheDocument();
  });

  it("reads the users again after a password reset", async () => {
    const identity = startAs(ADMIN, ADMIN_PERMS);
    renderApp();
    const dialog = await openUser("viewer");
    await waitFor(() => {
      expect(identity.reads()).toBe(2); // opened the tab, opened the dialog
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "Reset password" }));
    fireEvent.change(within(dialog).getByLabelText("New password"), {
      target: { value: "plum-tractor-42" },
    });

    fireEvent.click(within(dialog).getByRole("button", { name: "Reset password" }));

    await within(dialog).findByText("Password reset.");
    await waitFor(() => {
      expect(identity.reads()).toBe(3);
    });
  });

  it("asks the overwrite question when step 2 of Add user meets someone else's change", async () => {
    const identity = startAs(ADMIN, ADMIN_PERMS);
    renderApp();
    const dialog = await openAddUser();
    fillStepOne(dialog, "newcomer", "plum-tractor-41");
    const step2 = await screen.findByRole("dialog", { name: "Capabilities for newcomer" });
    fireEvent.click(within(step2).getByRole("button", { name: "Viewer" }));
    someoneElseChanges(identity, "newcomer", ["write:reset"]);

    fireEvent.click(within(step2).getByRole("button", { name: "Save capabilities" }));

    await screen.findByRole("alertdialog", {
      name: "newcomer was changed while you were editing",
    });
  });

  it("leaves step 2's choice staged on the new user's row when it can't be saved", async () => {
    startAs(ADMIN, ADMIN_PERMS);
    server.use(
      http.put("/api/users/newcomer/capabilities", () => new HttpResponse(null, { status: 500 })),
    );
    renderApp();
    const dialog = await openAddUser();
    fillStepOne(dialog, "newcomer", "plum-tractor-41");
    const step2 = await screen.findByRole("dialog", { name: "Capabilities for newcomer" });
    fireEvent.click(within(step2).getByRole("button", { name: "Viewer" }));

    fireEvent.click(within(step2).getByRole("button", { name: "Save capabilities" }));

    await waitFor(() => {
      expect(
        within(rowOf("newcomer")).getByText("The server ran into a problem. Try again shortly."),
      ).toBeInTheDocument();
    });
    expect(square("newcomer", "See sensor readings")).toHaveAccessibleDescription("Not saved yet.");
  });
});
