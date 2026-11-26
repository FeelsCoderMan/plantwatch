import styles from "@/components/StateBadge/StateBadge.module.css";

// Tone is what a state's colour says: ok (green: running), caution (amber:
// abnormal), fault (red: failed), auto (blue: the system acting on its own),
// neutral (grey).
export type Tone = "ok" | "caution" | "fault" | "auto" | "neutral";

// BadgeState is how one state looks: its word, its colour, and whether its
// dot is hollow (not known yet). Each section keeps one table of these.
export type BadgeState = {
  label: string; // the state as a word: colour is never the only signal
  tone: Tone;
  outline?: boolean;
};

// StateBadge shows one state as a coloured dot and its word.
export function StateBadge({ state }: { state: BadgeState }) {
  return (
    <span className={styles.badge} data-tone={state.tone} data-outline={state.outline ?? undefined}>
      <span className={styles.dot} aria-hidden="true" />
      <span>{state.label}</span>
    </span>
  );
}
