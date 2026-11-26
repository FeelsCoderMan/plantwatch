import type { Band, FanControl, FanMode } from "@/api/schema";

// Draft is what the operator has typed or chosen: thresholds as typed, so an
// emptied field stays empty.
export type Draft = { mode: FanMode; upper: string; lower: string };

// Refusal is why a save failed: per field, or in general.
export type Refusal = { fields: Partial<Record<string, string>>; general?: string };

// FormStatus is where the form stands: editing, saving, or asking whether to
// save over someone else's change (theirs).
export type FormStatus =
  { kind: "editing" } | { kind: "saving" } | { kind: "conflict"; theirs: FanControl };

// FormState is the Fan control form as a state machine: the draft, the last
// refusal (shown under its field until a new answer replaces it), and the status.
export type FormState = { draft: Draft; refusal: Refusal; status: FormStatus };

// FormAction is each step the form can take.
export type FormAction =
  | { type: "edited"; field: "mode"; value: FanMode }
  | { type: "edited"; field: "upper" | "lower"; value: string }
  | { type: "saveStarted" }
  | { type: "saved" }
  | { type: "refused"; refusal: Refusal }
  | { type: "conflicted"; theirs: FanControl }
  | { type: "back" };

// openForm is the form opened on the settings shown, nothing refused.
export function openForm(current: { mode: FanMode; band: Band }): FormState {
  return {
    draft: {
      mode: current.mode,
      upper: String(current.band.upper),
      lower: String(current.band.lower),
    },
    refusal: { fields: {} },
    status: { kind: "editing" },
  };
}

// formReducer is the form's state machine, as a reducer: editing → saving → editing (saved
// or refused) | conflict (theirs) → saving (mine over theirs) | editing (back).
export function formReducer(state: FormState, action: FormAction): FormState {
  switch (action.type) {
    case "edited":
      return { ...state, draft: { ...state.draft, [action.field]: action.value } };
    case "saveStarted":
      return { ...state, status: { kind: "saving" } };
    case "saved":
    case "back":
      return { ...state, status: { kind: "editing" } };
    case "refused":
      return { ...state, refusal: action.refusal, status: { kind: "editing" } };
    case "conflicted":
      return { ...state, status: { kind: "conflict", theirs: action.theirs } };
  }
}
