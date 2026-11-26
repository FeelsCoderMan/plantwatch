import { useEffect, useId, useRef, type KeyboardEvent, type ReactNode } from "react";
import { FOCUSABLE } from "@/components/constants";
import styles from "@/components/Dialog/Dialog.module.css";

type Props = {
  title: string;
  onClose: () => void; // Esc, or the content's own Cancel
  narrow?: boolean; // a short form: a narrower box
  children: ReactNode;
};

// Dialog is a modal over the dimmed console: focus moves to its first field
// when it opens and back to what opened it when it closes; Tab stays inside;
// Esc closes it without saving.
export function Dialog({ title, onClose, narrow = false, children }: Props) {
  const id = useId();
  const box = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const opener = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    box.current?.querySelector<HTMLElement>(FOCUSABLE)?.focus();
    return () => opener?.focus();
  }, []);

  function onKeyDown(e: KeyboardEvent) {
    if (e.key === "Escape") {
      e.stopPropagation();
      onClose();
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
        role="dialog"
        aria-modal="true"
        aria-labelledby={id}
        className={styles.dialog}
        data-narrow={narrow || undefined}
        onKeyDown={onKeyDown}
      >
        <h2 id={id} className={styles.title}>
          {title}
        </h2>
        {children}
      </div>
    </div>
  );
}

// keepFocusInside wraps Tab from the last field to the first, and Shift+Tab
// from the first to the last.
function keepFocusInside(e: KeyboardEvent, box: HTMLElement | null) {
  const fields = [...(box?.querySelectorAll<HTMLElement>(FOCUSABLE) ?? [])];
  const first = fields.at(0);
  const last = fields.at(-1);
  if (e.shiftKey && document.activeElement === first) {
    e.preventDefault();
    last?.focus();
  } else if (!e.shiftKey && document.activeElement === last) {
    e.preventDefault();
    first?.focus();
  }
}
