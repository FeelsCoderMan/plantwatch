import { useState } from "react";
import { LEGEND_TEXT } from "@/components/constants";
import { Dialog } from "@/components/Dialog/Dialog";
import { StateBadge, type BadgeState } from "@/components/StateBadge/StateBadge";
import styles from "@/components/StateLegend/StateLegend.module.css";

// LegendEntry is one state a section can show, and what it means.
export type LegendEntry = BadgeState & { meaning: string };

type Props = {
  name: string; // the button's accessible name, e.g. "What Fan control's modes mean"
  title: string; // the dialog's title
  entries: readonly LegendEntry[];
};

// StateLegend is a section's "ⓘ" button: it opens a dialog listing every
// state the section can show, as its coloured word, with what it means.
export function StateLegend({ name, title, entries }: Props) {
  const [open, setOpen] = useState(false);
  const close = () => {
    setOpen(false);
  };
  return (
    <>
      <button
        type="button"
        className={styles.button}
        aria-label={name}
        title={name}
        onClick={() => {
          setOpen(true);
        }}
      >
        <span aria-hidden="true">{LEGEND_TEXT.mark}</span>
      </button>
      {open && (
        <Dialog title={title} onClose={close}>
          <dl className={styles.list}>
            {entries.map((e) => (
              <div key={e.label} className={styles.entry}>
                <dt>
                  <StateBadge state={e} />
                </dt>
                <dd className={styles.meaning}>{e.meaning}</dd>
              </div>
            ))}
          </dl>
          <button type="button" className={styles.close} onClick={close}>
            {LEGEND_TEXT.close}
          </button>
        </Dialog>
      )}
    </>
  );
}
