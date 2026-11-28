import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { http, HttpResponse, type HttpResponseResolver } from "msw";
import { FRESH, OLD, OPERATOR_PERMS, VIEWER_PERMS } from "@/test/constants";
import { serveLive, type LiveServer } from "@/test/live";
import {
  byTextOrLabel,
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

// The Fan control section: why the fan is in its state, at a glance.
type SectionCase = {
  name: string;
  settings?: object; // GET /api/fan-control changes
  measuredAt?: string; // when the temperature was measured
  fan?: boolean | null; // Fan 1's confirmed state
  act?: (live: LiveServer) => void;
  shows: string[];
  hides?: string[];
};

const sectionCases: SectionCase[] = [
  {
    name: "in Auto: the Band in words, the temperature, and the fan's state",
    shows: [
      "Auto",
      "Fan 1 turns on above 30.0 °C and off below 27.0 °C.",
      "28.4 °C",
      "Fan 1 is off",
    ],
    hides: ["Holding: no fresh temperature.", "Manual"],
  },
  {
    name: "in Manual: the fan is switched by hand, and the Band waits for Auto",
    settings: { mode: "manual" },
    fan: true,
    shows: [
      "Manual",
      "Fan 1 is switched by hand. In Auto it turns on above 30.0 °C and off below 27.0 °C.",
      "Fan 1 is on",
    ],
  },
  {
    name: "without a fresh temperature Fan control says it is holding",
    measuredAt: OLD,
    shows: ["Holding: no fresh temperature."],
  },
  {
    name: "the fan's state is unknown while the relay card isn't answering",
    fan: null,
    shows: ["Fan 1's state is unknown"],
    hides: ["Fan 1 is off", "Fan 1 is on"],
  },
  {
    name: "a pushed change updates the section at once",
    act: (live) => {
      live.pushFanControl(
        fanControl({
          mode: "auto",
          lower: 25,
          upper: 28.5,
          version: 1,
          updated_by: "operator2",
          updated_at: FRESH,
        }),
      );
    },
    shows: ["Fan 1 turns on above 28.5 °C and off below 25.0 °C."],
    hides: ["Fan 1 turns on above 30.0 °C and off below 27.0 °C."],
  },
];

describe("Fan control", () => {
  it.each(sectionCases)(
    "$name",
    async ({ settings = {}, measuredAt = FRESH, fan = false, act, shows, hides = [] }) => {
      startAt();
      serveInOrder([() => HttpResponse.json([temperature(28.4, measuredAt)])]);
      serveSession([sessionAs("operator", OPERATOR_PERMS)]);
      server.use(
        http.get("/api/fan-control", () => HttpResponse.json([fanControl(settings)])),
        http.get("/api/relays", () =>
          HttpResponse.json(channels([fan, false, false, false, false, false, false, false])),
        ),
      );
      const live = serveLive();

      renderApp();
      if (act) {
        await expectScreen(inSection, ["Fan 1 turns on above 30.0 °C and off below 27.0 °C."], []); // live before the push
        act(live);
      }

      await expectScreen(inSection, shows, hides);
    },
  );
});

// inSection finds text only inside the Fan control section.
const inSection = {
  find: async (text: string) => {
    const section = await screen.findByRole("region", { name: "Fan control" });
    return within(section)
      .findAllByText(text, { exact: true })
      .catch(() => []);
  },
  query: (text: string) => {
    const section = screen.queryByRole("region", { name: "Fan control" });
    return section ? within(section).queryAllByText(text, { exact: true }) : [];
  },
};

describe("Changing Fan control", () => {
  it.each([
    { who: "an operator (write:thresholds)", perms: OPERATOR_PERMS, offered: true },
    { who: "a viewer", perms: VIEWER_PERMS, offered: false },
  ])("Change settings is offered to $who: $offered", async ({ perms, offered }) => {
    startConsole(perms);

    await expectScreen(inSection, ["Fan 1 turns on above 30.0 °C and off below 27.0 °C."], []);

    expect(screen.queryAllByRole("button", { name: "Change settings" })).toHaveLength(
      offered ? 1 : 0,
    );
  });

  it("saves the form based on the version shown, then shows what was saved", async () => {
    startConsole(OPERATOR_PERMS);
    const sent = servePut(() =>
      HttpResponse.json(
        fanControl({
          mode: "manual",
          lower: 26,
          upper: 29,
          version: 1,
          updated_by: "operator",
          updated_at: FRESH,
        }),
      ),
    );
    await openForm();

    fireEvent.click(screen.getByRole("radio", { name: "Manual" }));
    fillIn("Turn on above", "29");
    fillIn("Turn off below", "26");
    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));

    await expectScreen(
      inSection,
      ["Fan 1 is switched by hand. In Auto it turns on above 29.0 °C and off below 26.0 °C."],
      ["Save changes"],
    );
    expect(sent()).toEqual([{ mode: "manual", lower: 26, upper: 29, version: 0 }]);
  });

  it.each([
    {
      code: "band_too_narrow",
      field: "upper",
      says: "Must be at least 0.5 °C above the off temperature.",
    },
    { code: "out_of_range", field: "lower", says: "Must be between 18.0 and 35.0 °C." },
    { code: "too_precise", field: "upper", says: "Use one decimal place at most." },
  ])(
    "a refused $field ($code) is explained, and the form stays open",
    async ({ code, field, says }) => {
      startConsole(OPERATOR_PERMS);
      servePut(() => HttpResponse.json({ field, error_code: code }, { status: 400 }));
      await openForm();

      fireEvent.click(screen.getByRole("button", { name: "Save changes" }));

      const input = screen.getByLabelText(field === "upper" ? "Turn on above" : "Turn off below");
      await expectScreen(byTextOrLabel, [says, "Save changes"], []);
      expect(input).toHaveAccessibleDescription(says);
      expect(input).toHaveAttribute("aria-invalid", "true");
    },
  );

  it("a Band conflicting with another rule on a shared fan is refused in words", async () => {
    startConsole(OPERATOR_PERMS);
    servePut(() => HttpResponse.json({ error_code: "rules_conflict" }, { status: 409 }));
    await openForm();
    fillIn("Turn on above", "26");
    fillIn("Turn off below", "20");

    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));

    await expectScreen(
      byTextOrLabel,
      [
        "Another Fan control rule drives the same fan, and this Band doesn't overlap its Band, so the fan would be told to turn on and off at once. Choose a Band that overlaps it.",
      ],
      [],
    );
  });

  it("every rule has its own panel, in configured order", async () => {
    startAt();
    serveInOrder([() => HttpResponse.json([temperature(28.4, FRESH)])]);
    serveSession([sessionAs("operator", OPERATOR_PERMS)]);
    server.use(
      http.get("/api/fan-control", () =>
        HttpResponse.json([
          fanControl(),
          fanControl({
            rule: "booster",
            channels: [{ channel: 7, label: "Spare 7" }],
            lower: 31,
            upper: 33,
          }),
        ]),
      ),
    );
    serveLive();

    renderApp();

    const sentences = await screen.findAllByText(/turns on above/);
    expect(sentences.map((p) => p.textContent)).toEqual([
      "Fan 1 turns on above 30.0 °C and off below 27.0 °C.",
      "Spare 7 turns on above 33.0 °C and off below 31.0 °C.",
    ]);
  });

  it("an emptied field is sent as missing, and asked for", async () => {
    startConsole(OPERATOR_PERMS);
    const sent = servePut(() =>
      HttpResponse.json({ field: "upper", error_code: "required" }, { status: 400 }),
    );
    await openForm();
    fillIn("Turn on above", "");

    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));

    await expectScreen(byTextOrLabel, ["Enter a temperature."], []);
    expect(sent()).toEqual([{ mode: "auto", lower: 27, upper: null, version: 0 }]);
  });

  it("Change settings opens the settings in a dialog, focused on its first field", async () => {
    startConsole(OPERATOR_PERMS);
    await openForm();

    const dialog = screen.getByRole("dialog", { name: "Fan control settings" });
    expect(dialog).toHaveAttribute("aria-modal", "true");
    expect(within(dialog).getByRole("radio", { name: "Auto" })).toHaveFocus();
  });

  it.each([
    {
      name: "Esc",
      close: () => fireEvent.keyDown(screen.getByLabelText("Turn on above"), { key: "Escape" }),
    },
    {
      name: "Cancel",
      close: () => fireEvent.click(screen.getByRole("button", { name: "Cancel" })),
    },
  ])("$name closes the dialog and hands focus back to Change settings", async ({ close }) => {
    startConsole(OPERATOR_PERMS);
    await openForm();

    close();

    expect(screen.queryByRole("dialog", { name: "Fan control settings" })).toBeNull();
    expect(screen.getByRole("button", { name: "Change settings" })).toHaveFocus();
  });

  it("Cancel closes the form and sends nothing", async () => {
    startConsole(OPERATOR_PERMS);
    const sent = servePut(() => HttpResponse.json(fanControl()));
    await openForm();
    fillIn("Turn on above", "33");

    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));

    await expectScreen(
      inSection,
      ["Fan 1 turns on above 30.0 °C and off below 27.0 °C."],
      ["Save changes"],
    );
    expect(sent()).toEqual([]);
  });
});

// startConsole signs in with perms, in front of a fresh 28.4 °C and Fan 1 off.
function startConsole(perms: string[]): LiveServer {
  startAt();
  serveInOrder([() => HttpResponse.json([temperature(28.4, FRESH)])]);
  serveSession([sessionAs("operator", perms)]);
  const live = serveLive();
  renderApp();
  return live;
}

// servePut answers PUT /api/fan-control/fan-1 and returns the bodies sent.
function servePut(answer: HttpResponseResolver): () => unknown[] {
  const bodies: unknown[] = [];
  server.use(
    http.put("/api/fan-control/fan-1", async (info) => {
      bodies.push(await info.request.clone().json());
      return answer(info);
    }),
  );
  return () => bodies;
}

// openForm presses Change settings as a person does: focusing it, then
// clicking (jsdom's click alone doesn't move focus).
async function openForm() {
  const change = await screen.findByRole("button", { name: "Change settings" });
  change.focus();
  fireEvent.click(change);
  await screen.findByRole("button", { name: "Save changes" });
}

function fillIn(label: string, value: string) {
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
}

describe("Saving over someone else's change", () => {
  // Someone else saved Auto 26–29 °C (version 2) while this form showed version 0.
  // another rule, saved by someone else too: the re-read must pick this rule's.
  const otherRule = fanControl({
    rule: "booster",
    channels: [{ channel: 7, label: "Spare 7" }],
    version: 9,
    updated_by: "operator3",
    updated_at: FRESH,
  });
  const theirs = fanControl({
    mode: "auto",
    lower: 26,
    upper: 29,
    version: 2,
    updated_by: "operator2",
    updated_at: FRESH,
  });

  it("a change pushed while the form is open doesn't move what the save is based on", async () => {
    const live = startConsole(OPERATOR_PERMS);
    const sent = servePut(() =>
      HttpResponse.json({ error_code: "settings_changed" }, { status: 409 }),
    );
    await openForm();

    live.pushFanControl(theirs); // someone else saves; the section behind the form updates
    await expectScreen(byTextOrLabel, ["29.0"], []);
    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));

    await screen.findByRole("alertdialog", {
      name: "Fan control was changed while you were editing",
    });
    expect(sent()).toEqual([{ mode: "auto", lower: 27, upper: 30, version: 0 }]);
  });

  it.each([
    {
      name: "the dialog says who changed what, and Save my changes saves over theirs",
      choose: () => fireEvent.click(screen.getByRole("button", { name: "Save my changes" })),
      shows: [
        "Fan 1 is switched by hand. In Auto it turns on above 31.0 °C and off below 28.0 °C.",
      ],
      wantSent: [
        { mode: "manual", lower: 28, upper: 31, version: 0 },
        { mode: "manual", lower: 28, upper: 31, version: 2 },
      ],
      formOpen: false,
    },
    {
      name: "Keep their changes closes the form and shows theirs",
      choose: () => fireEvent.click(screen.getByRole("button", { name: "Keep their changes" })),
      shows: ["Fan 1 turns on above 29.0 °C and off below 26.0 °C."],
      wantSent: [{ mode: "manual", lower: 28, upper: 31, version: 0 }],
      formOpen: false,
    },
    {
      name: "Esc goes back to the form with your values",
      choose: () => fireEvent.keyDown(screen.getByRole("alertdialog"), { key: "Escape" }),
      shows: [],
      wantSent: [{ mode: "manual", lower: 28, upper: 31, version: 0 }],
      formOpen: true,
    },
  ])("$name", async ({ choose, shows, wantSent, formOpen }) => {
    startConsole(OPERATOR_PERMS);
    let gets = 0;
    server.use(
      http.get("/api/fan-control", () => {
        gets++;
        return HttpResponse.json(gets === 1 ? [fanControl()] : [theirs, otherRule]); // the back-fill, then the re-read after the 409 (every rule)
      }),
    );
    let puts = 0;
    const sent = servePut(() => {
      puts++;
      return puts === 1
        ? HttpResponse.json({ error_code: "settings_changed" }, { status: 409 })
        : HttpResponse.json(
            fanControl({
              mode: "manual",
              lower: 28,
              upper: 31,
              version: 3,
              updated_by: "operator",
              updated_at: FRESH,
            }),
          );
    });
    await openForm();
    fireEvent.click(screen.getByRole("radio", { name: "Manual" }));
    fillIn("Turn on above", "31");
    fillIn("Turn off below", "28");
    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));

    const dialog = await screen.findByRole("alertdialog", {
      name: "Fan control was changed while you were editing",
    });
    expect(screen.getByRole("dialog", { name: "Fan control settings" })).toContainElement(dialog); // asked inside the settings
    for (const text of [
      "operator2 changed it at 10:42:06. It is now:",
      "Auto, on above 29.0 °C, off below 26.0 °C",
      "Your changes:",
      "Manual, on above 31.0 °C, off below 28.0 °C",
      "Save your changes over theirs?",
    ]) {
      expect(within(dialog).getByText(text)).toBeInTheDocument();
    }
    expect(within(dialog).getByRole("button", { name: "Keep their changes" })).toHaveFocus();

    choose();

    await waitFor(() => {
      expect(screen.queryByRole("alertdialog")).toBeNull();
    });
    await expectScreen(inSection, shows, []);
    expect(sent()).toEqual(wantSent);
    if (formOpen) {
      expect(screen.getByRole("dialog", { name: "Fan control settings" })).toBeInTheDocument();
      expect(screen.getByLabelText("Turn on above")).toHaveValue("31");
      expect(screen.getByLabelText("Turn off below")).toHaveValue("28");
    } else {
      expect(screen.queryByRole("button", { name: "Save changes" })).toBeNull();
    }
  });
});
