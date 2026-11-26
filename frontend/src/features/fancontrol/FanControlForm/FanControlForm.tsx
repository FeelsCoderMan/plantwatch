import { useId, useState, type SubmitEvent } from "react";
import { asError, BackendErrorAnswer } from "@/api/errors";
import { fieldMessage, messageFor } from "@/api/errorMessages";
import { fetchFanControl, saveFanControl, type BandInput } from "@/api/fanControl";
import { fanModeJson, type Band, type FanControl, type FanMode } from "@/api/schema";
import { FAN_CONTROL_TEXT, FIELDS, SETTINGS_CHANGED } from "@/features/fancontrol/constants";
import { FAN_MODE_NAMES } from "@/lib/constants";
import { ConfirmOverwrite } from "@/features/fancontrol/ConfirmOverwrite/ConfirmOverwrite";
import { useLiveFeed } from "@/features/live/LiveProvider/LiveProvider";
import styles from "@/features/fancontrol/FanControlForm/FanControlForm.module.css";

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
  const [mode, setMode] = useState<FanMode>(current.mode);
  const [upper, setUpper] = useState(String(current.band.upper));
  const [lower, setLower] = useState(String(current.band.lower));
  const [saving, setSaving] = useState(false);
  const [refusal, setRefusal] = useState<Refusal>({ fields: {} });
  const [theirs, setTheirs] = useState<FanControl | undefined>(undefined);
  const mine = { mode, band: { lower: temperatureIn(lower), upper: temperatureIn(upper) } };
  const mineInFull = completeBand(mine.band); // the backend checks values before versions, so a 409 means both are given

  // save saves mine as the version after basedOn; a 409 settings_changed
  // reads theirs and asks.
  async function save(basedOn: number) {
    setSaving(true);
    setTheirs(undefined);
    try {
      feed.confirmFanControl(await saveFanControl(mine.mode, mine.band, basedOn, requestTimeoutMs));
      onDone();
    } catch (error) {
      await explain(asError(error));
    } finally {
      setSaving(false);
    }
  }

  async function explain(error: Error) {
    if (!isSettingsChanged(error)) {
      setRefusal(refusalOf(error));
      return;
    }
    try {
      const now = await fetchFanControl(requestTimeoutMs);
      feed.confirmFanControl(now);
      setTheirs(now);
    } catch (readError) {
      setRefusal(refusalOf(asError(readError)));
    }
  }

  function submit(event: SubmitEvent) {
    event.preventDefault();
    void save(openedWith);
  }

  return (
    <form className={styles.form} onSubmit={submit} noValidate>
      {theirs && mineInFull && (
        <ConfirmOverwrite
          theirs={theirs}
          mine={{ mode, band: mineInFull }}
          onSaveMine={() => void save(theirs.version)}
          onKeepTheirs={onDone}
          onBack={() => {
            setTheirs(undefined);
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
              checked={mode === m}
              onChange={() => {
                setMode(m);
              }}
            />
            {FAN_MODE_NAMES[m]}
          </label>
        ))}
      </fieldset>
      <Threshold
        label={FAN_CONTROL_TEXT.upper}
        value={upper}
        onChange={setUpper}
        problem={refusal.fields[FIELDS.upper]}
      />
      <Threshold
        label={FAN_CONTROL_TEXT.lower}
        value={lower}
        onChange={setLower}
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

// Refusal is why a save failed: per field, or in general.
type Refusal = { fields: Partial<Record<string, string>>; general?: string };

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
