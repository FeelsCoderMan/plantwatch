import { describe, expect, it } from "vitest";
import { fanControlJson } from "@/api/schema";
import {
  formReducer,
  openForm,
  type FormAction,
  type FormState,
} from "@/features/fan-control/formState";

// The Fan control form's state machine: what each step does, from each state.
// A refusal stays under its field until a new answer replaces it.
const theirs = fanControlJson.parse({
  rule: "fan-1",
  channels: [{ channel: 1, label: "Fan 1" }],
  mode: "manual",
  lower: 26,
  upper: 29,
  version: 4,
  updated_by: "operator2",
  updated_at: "2026-11-26T10:00:00Z",
});
const opened = openForm({ mode: "auto", band: { lower: 27, upper: 30 } });
const refusal = { fields: { upper: "Must be above the lower threshold." } };
const editing: FormState = opened;
const refused: FormState = { ...opened, refusal };
const saving: FormState = { ...refused, status: { kind: "saving" } };
const conflict: FormState = { ...opened, status: { kind: "conflict", theirs } };

describe("formReducer", () => {
  it.each<{ name: string; from: FormState; action: FormAction; want: FormState }>([
    {
      name: "the form opens with the settings shown, nothing refused",
      from: opened,
      action: { type: "edited", field: "mode", value: "auto" },
      want: {
        draft: { mode: "auto", upper: "30", lower: "27" },
        refusal: { fields: {} },
        status: { kind: "editing" },
      },
    },
    {
      name: "typing changes only the draft; a refusal stays until replaced",
      from: refused,
      action: { type: "edited", field: "upper", value: "31" },
      want: { ...refused, draft: { ...refused.draft, upper: "31" } },
    },
    {
      name: "choosing a Mode changes the draft",
      from: editing,
      action: { type: "edited", field: "mode", value: "manual" },
      want: { ...editing, draft: { ...editing.draft, mode: "manual" } },
    },
    {
      name: "saving keeps showing the last refusal",
      from: refused,
      action: { type: "saveStarted" },
      want: saving,
    },
    {
      name: "a refused save shows why and lets the operator edit",
      from: saving,
      action: {
        type: "refused",
        refusal: { fields: {}, general: "The server ran into a problem." },
      },
      want: {
        ...saving,
        refusal: { fields: {}, general: "The server ran into a problem." },
        status: { kind: "editing" },
      },
    },
    {
      name: "a save over someone else's change asks, showing theirs",
      from: saving,
      action: { type: "conflicted", theirs },
      want: { ...saving, status: { kind: "conflict", theirs } },
    },
    {
      name: "going back from the question returns to editing",
      from: conflict,
      action: { type: "back" },
      want: editing,
    },
    {
      name: "saving over theirs leaves the question",
      from: conflict,
      action: { type: "saveStarted" },
      want: { ...conflict, status: { kind: "saving" } },
    },
    {
      name: "a save that went through returns to editing (the form then closes)",
      from: saving,
      action: { type: "saved" },
      want: { ...saving, status: { kind: "editing" } },
    },
  ])("$name", ({ from, action, want }) => {
    expect(formReducer(from, action)).toEqual(want);
  });
});
