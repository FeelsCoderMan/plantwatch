import { useId, useReducer, useState, type SubmitEvent } from "react";
import { asError, BackendErrorAnswer } from "@/api/errors";
import { fieldMessage, messageFor } from "@/api/errorMessages";
import { fetchFanControls, saveFanControl, type BandInput } from "@/api/fanControl";
import { fanModeJson, type Band, type FanControl } from "@/api/schema";
import {
  FAN_CONTROL_TEXT,
  FIELDS,
  OVERWRITE_TITLE,
  SETTINGS_CHANGED,
} from "@/features/fan-control/constants";
import { changedBy, settingsSummary } from "@/features/fan-control/describe";
import { FAN_MODE_NAMES } from "@/lib/constants";
import { OverwriteQuestion } from "@/components/OverwriteQuestion/OverwriteQuestion";
import { OVERWRITE_TEXT } from "@/components/constants";
import { formReducer, openForm, type Refusal } from "@/features/fan-control/formState";
import { useLiveFeed } from "@/live/LiveProvider/LiveProvider";
import styles from "@/features/fan-control/FanControlForm/FanControlForm.module.css";

type Props = {
  current: FanControl; // the settings the form opens with; a save is based on their version
  requestTimeoutMs: number;
  onDone: () => void; // saved, or cancelled
};

// FanControlForm edits Mode and the Band. A save is based on the version the
// form started from; a refused value is explained under its field. If someone
// saved meanwhile, it asks before saving over their change.
export function FanControlForm({ current, requestTimeoutMs, onDone }: Props) {
  const feed = useLiveFeed();
  const [openedWith] = useState(current.version); // pushes while open never move it
  const [form, dispatch] = useReducer(formReducer, current, openForm);
  const { draft, refusal, status } = form;
  const saving = status.kind === "saving";
  const theirs = status.kind === "conflict" ? status.theirs : undefined;
  const mine = {
    mode: draft.mode,
    band: { lower: temperatureIn(draft.lower), upper: temperatureIn(draft.upper) },
  };
  const mineInFull = completeBand(mine.band); // the backend checks values before versions, so a 409 means both are given

  // save saves mine as the version after basedOn; a 409 settings_changed
  // reads theirs and asks.
  async function save(basedOn: number) {
    dispatch({ type: "saveStarted" });
    try {
      feed.confirmFanControl(
        await saveFanControl(current.rule, mine.mode, mine.band, basedOn, requestTimeoutMs),
      );
      dispatch({ type: "saved" });
      onDone();
    } catch (error) {
      await explain(asError(error));
    }
  }

  async function explain(error: Error) {
    if (!isSettingsChanged(error)) {
      dispatch({ type: "refused", refusal: refusalOf(error) });
      return;
    }
    try {
      const now = (await fetchFanControls(requestTimeoutMs)).find((f) => f.rule === current.rule);
      if (now === undefined) {
        dispatch({ type: "refused", refusal: refusalOf(error) }); // the rule is gone (configuration changed)
        return;
      }
      feed.confirmFanControl(now); // only this rule's: live pushes keep the others
      dispatch({ type: "conflicted", theirs: now });
    } catch (readError) {
      dispatch({ type: "refused", refusal: refusalOf(asError(readError)) });
    }
  }

  function submit(event: SubmitEvent) {
    event.preventDefault();
    void save(openedWith);
  }

  return (
    <form className={styles.form} onSubmit={submit} noValidate>
      {theirs && mineInFull && (
        <OverwriteQuestion
          title={OVERWRITE_TITLE}
          changedBy={changedBy(theirs, OVERWRITE_TEXT.someone)}
          theirs={settingsSummary(theirs)}
          mine={settingsSummary({ mode: draft.mode, band: mineInFull })}
          onSaveMine={() => void save(theirs.version)}
          onKeepTheirs={onDone}
          onBack={() => {
            dispatch({ type: "back" });
          }}
        />
      )}
      <fieldset className={styles.modes}>
        <legend className={styles.legend}>{FAN_CONTROL_TEXT.mode}</legend>
        {fanModeJson.options.map((m) => (
          <label key={m} className={styles.mode}>
            <input
              type="radio"
              name="mode"
              value={m}
              checked={draft.mode === m}
              onChange={() => {
                dispatch({ type: "edited", field: "mode", value: m });
              }}
            />
            {FAN_MODE_NAMES[m]}
          </label>
        ))}
      </fieldset>
      <Threshold
        label={FAN_CONTROL_TEXT.upper}
        value={draft.upper}
        onChange={(value) => {
          dispatch({ type: "edited", field: "upper", value });
        }}
        problem={refusal.fields[FIELDS.upper]}
      />
      <Threshold
        label={FAN_CONTROL_TEXT.lower}
        value={draft.lower}
        onChange={(value) => {
          dispatch({ type: "edited", field: "lower", value });
        }}
        problem={refusal.fields[FIELDS.lower]}
      />
      {refusal.general && (
        <p role="alert" className={styles.problem}>
          {refusal.general}
        </p>
      )}
      <div className={styles.actions}>
        <button type="submit" className={styles.primary} disabled={saving}>
          {saving ? FAN_CONTROL_TEXT.saving : FAN_CONTROL_TEXT.save}
        </button>
        <button type="button" className={styles.secondary} onClick={onDone}>
          {FAN_CONTROL_TEXT.cancel}
        </button>
      </div>
    </form>
  );
}

type ThresholdProps = {
  label: string;
  value: string;
  onChange: (v: string) => void;
  problem: string | undefined;
};

// Threshold is one temperature field, °C, with its refusal under it.
function Threshold({ label, value, onChange, problem }: ThresholdProps) {
  const id = useId();
  const problemId = `${id}-problem`;
  return (
    <div className={styles.field}>
      <label htmlFor={id} className={styles.fieldLabel}>
        {label}
      </label>
      <span className={styles.input}>
        <input
          id={id}
          type="text"
          inputMode="decimal"
          value={value}
          aria-invalid={problem !== undefined}
          aria-describedby={problem ? problemId : undefined}
          onChange={(e) => {
            onChange(e.target.value);
          }}
        />
        <span aria-hidden="true">°C</span>
      </span>
      {problem && (
        <p id={problemId} className={styles.problem}>
          {problem}
        </p>
      )}
    </div>
  );
}

// temperatureIn reads a typed threshold: empty is missing (null), so the
// backend asks for it rather than calling 0 °C out of range.
function temperatureIn(typed: string): number | null {
  return typed.trim() === "" ? null : Number(typed);
}

// hasFieldProblems reports whether any field was refused.
function hasFieldProblems(fields: Partial<Record<string, string>>): boolean {
  return Object.keys(fields).length > 0;
}

// completeBand is b when both thresholds are given.
function completeBand(b: BandInput): Band | undefined {
  return b.lower === null || b.upper === null ? undefined : { lower: b.lower, upper: b.upper };
}

// isSettingsChanged reports whether a save was refused for being based on
// settings someone has since changed.
function isSettingsChanged(error: Error): boolean {
  return error instanceof BackendErrorAnswer && error.codes.includes(SETTINGS_CHANGED);
}

// refusalOf explains a failed save: each refused field under itself, anything
// else in one line.
function refusalOf(error: Error): Refusal {
  if (!(error instanceof BackendErrorAnswer)) {
    return { fields: {}, general: messageFor(error) };
  }
  const fields: Partial<Record<string, string>> = {};
  for (const p of error.problems) {
    const message = p.field === undefined ? undefined : fieldMessage(p.code);
    if (p.field !== undefined && message !== undefined) {
      fields[p.field] = message;
    }
  }
  return hasFieldProblems(fields) ? { fields } : { fields, general: messageFor(error) };
}
