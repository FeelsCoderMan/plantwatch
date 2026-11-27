import { AlertDialog } from "@/components/AlertDialog/AlertDialog";
import { OVERWRITE_TEXT } from "@/components/constants";
import styles from "@/components/OverwriteQuestion/OverwriteQuestion.module.css";

type Props = {
  title: string; // what was changed: "Fan control was changed while you were editing"
  changedBy: string; // who changed it, and when: "operator2 changed it at 10:42:06"
  theirs: string; // what it is now, in words
  mine: string; // what this save tried, in words
  onSaveMine: () => void;
  onKeepTheirs: () => void;
  onBack: () => void; // Esc: back to editing, nothing lost
};

// OverwriteQuestion asks before a save replaces what someone else changed
// while it was being edited (Fan control's settings, a user's capabilities).
// Keeping their change is the safe choice, focused first.
export function OverwriteQuestion({
  title,
  changedBy,
  theirs,
  mine,
  onSaveMine,
  onKeepTheirs,
  onBack,
}: Props) {
  return (
    <AlertDialog
      title={title}
      choices={[
        { label: OVERWRITE_TEXT.saveMine, onChoose: onSaveMine },
        { label: OVERWRITE_TEXT.keepTheirs, onChoose: onKeepTheirs, safe: true },
      ]}
      onEscape={onBack}
    >
      <p>{`${changedBy}. ${OVERWRITE_TEXT.isNow}`}</p>
      <p className={styles.setting}>{theirs}</p>
      <p>{OVERWRITE_TEXT.yours}</p>
      <p className={styles.setting}>{mine}</p>
      <p className={styles.question}>{OVERWRITE_TEXT.question}</p>
    </AlertDialog>
  );
}
