import { useEffect, useId, useRef, type KeyboardEvent } from "react";
import type { Band, FanControl, FanMode } from "@/api/schema";
import { FAN_CONTROL_TEXT, OVERWRITE_TEXT } from "@/features/fancontrol/constants";
import { changedBy, settingsSummary } from "@/features/fancontrol/describe";
import styles from "@/features/fancontrol/ConfirmOverwrite/ConfirmOverwrite.module.css";

type Props = {
  theirs: FanControl; // the settings as saved now, by someone else
  mine: { mode: FanMode; band: Band }; // what this form tried to save
  onSaveMine: () => void;
  onKeepTheirs: () => void;
  onBack: () => void; // Esc: back to the form, nothing lost
};

// ConfirmOverwrite asks before a save replaces settings someone changed
// while the form was open. Focus starts on the safe choice and stays inside.
export function ConfirmOverwrite({ theirs, mine, onSaveMine, onKeepTheirs, onBack }: Props) {
  const titleId = useId();
  const keep = useRef<HTMLButtonElement>(null);
  const save = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    keep.current?.focus();
  }, []);

  function onKeyDown(e: KeyboardEvent) {
    if (e.key === "Escape") {
      e.preventDefault();
      onBack();
      return;
    }
    if (e.key === "Tab") {
      e.preventDefault(); // two buttons: Tab and Shift+Tab both move to the other
      (document.activeElement === keep.current ? save : keep).current?.focus();
    }
  }

  return (
    <div className={styles.backdrop}>
      <div
        role="alertdialog"
        aria-modal="true"
        aria-labelledby={titleId}
        className={styles.dialog}
        onKeyDown={onKeyDown}
      >
        <h2 id={titleId} className={styles.title}>
          {OVERWRITE_TEXT.title}
        </h2>
        <p>{`${changedBy(theirs, OVERWRITE_TEXT.someone)}. ${OVERWRITE_TEXT.isNow}`}</p>
        <p className={styles.setting}>
          {settingsSummary(FAN_CONTROL_TEXT.modes[theirs.mode], theirs.band)}
        </p>
        <p>{OVERWRITE_TEXT.yours}</p>
        <p className={styles.setting}>
          {settingsSummary(FAN_CONTROL_TEXT.modes[mine.mode], mine.band)}
        </p>
        <p className={styles.question}>{OVERWRITE_TEXT.question}</p>
        <div className={styles.actions}>
          <button ref={save} type="button" className={styles.secondary} onClick={onSaveMine}>
            {OVERWRITE_TEXT.saveMine}
          </button>
          <button ref={keep} type="button" className={styles.primary} onClick={onKeepTheirs}>
            {OVERWRITE_TEXT.keepTheirs}
          </button>
        </div>
      </div>
    </div>
  );
}
