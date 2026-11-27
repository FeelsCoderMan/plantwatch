import { ADMIN_TEXT } from "@/features/admin-panel/constants";
import { changesText } from "@/features/admin-panel/describe";
import styles from "@/features/admin-panel/SaveBar/SaveBar.module.css";

type Props = {
  count: number; // unsaved changes, at least one
  saving: boolean;
  onDiscard: () => void;
  onSave: () => void;
};

// SaveBar counts the board's unsaved changes, with Discard and Save changes.
export function SaveBar({ count, saving, onDiscard, onSave }: Props) {
  return (
    <section aria-label={ADMIN_TEXT.unsaved} className={styles.bar}>
      <span>{changesText(count)}</span>
      <div className={styles.actions}>
        <button type="button" className={styles.secondary} onClick={onDiscard} disabled={saving}>
          {ADMIN_TEXT.discard}
        </button>
        <button type="button" className={styles.primary} onClick={onSave} disabled={saving}>
          {saving ? ADMIN_TEXT.saving : ADMIN_TEXT.save}
        </button>
      </div>
    </section>
  );
}
