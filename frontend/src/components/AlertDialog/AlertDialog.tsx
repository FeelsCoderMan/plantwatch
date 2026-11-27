import { useEffect, useId, useRef, type KeyboardEvent, type ReactNode } from "react";
import { keepFocusInside } from "@/components/focus";
import styles from "@/components/AlertDialog/AlertDialog.module.css";

// Choice is one of the question's answers; the safe one is focused first
// and drawn as the primary button.
export type Choice = { label: string; onChoose: () => void; safe?: boolean };

type Props = {
  title: string; // the question
  choices: readonly Choice[]; // in reading order
  onEscape: () => void;
  children?: ReactNode; // what the question needs said
};

// AlertDialog is a question over the dimmed console that must be answered
// before going on (the base of Confirm and OverwriteQuestion). Focus starts
// on the safe choice, stays inside, and returns to what was focused before;
// Esc is onEscape.
export function AlertDialog({ title, choices, onEscape, children }: Props) {
  const titleId = useId();
  const box = useRef<HTMLDivElement>(null);
  const safe = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    const opener = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    safe.current?.focus();
    return () => opener?.focus();
  }, []);

  function onKeyDown(e: KeyboardEvent) {
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation(); // only this question closes, not a dialog behind it
      onEscape();
      return;
    }
    if (e.key === "Tab") {
      keepFocusInside(e, box.current);
    }
  }

  return (
    <div className={styles.backdrop}>
      <div
        ref={box}
        role="alertdialog"
        aria-modal="true"
        aria-labelledby={titleId}
        className={styles.dialog}
        onKeyDown={onKeyDown}
      >
        <h2 id={titleId} className={styles.title}>
          {title}
        </h2>
        {children}
        <div className={styles.actions}>
          {choices.map((c) => (
            <button
              key={c.label}
              ref={c.safe ? safe : undefined}
              type="button"
              className={c.safe ? styles.primary : styles.secondary}
              onClick={c.onChoose}
            >
              {c.label}
            </button>
          ))}
        </div>
      </div>
    </div>
  );
}
