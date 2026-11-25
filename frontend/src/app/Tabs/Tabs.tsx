import { useRef, type KeyboardEvent, type ReactNode } from "react";
import { ARROW_STEPS } from "@/app/constants";
import styles from "@/app/Tabs/Tabs.module.css";

export type Tab<Id extends string> = { id: Id; label: string };

type Props<Id extends string> = {
  label: string; // what the tabs choose between, for screen readers
  tabs: readonly Tab<Id>[];
  selected: Id;
  onSelect: (id: Id) => void;
};

// Tabs is an ARIA tab list: click a tab, or move between them with ← / →
// (focus follows). Each tab controls the TabPanel with the same id.
export function Tabs<Id extends string>({ label, tabs, selected, onSelect }: Props<Id>) {
  const buttons = useRef(new Map<Id, HTMLButtonElement>());

  function move(event: KeyboardEvent, from: Id) {
    const step = ARROW_STEPS[event.key];
    if (step === undefined) {
      return;
    }
    event.preventDefault();
    const next = neighbour(tabs, from, step);
    onSelect(next.id);
    buttons.current.get(next.id)?.focus();
  }

  return (
    <div role="tablist" aria-label={label} className={styles.tabs}>
      {tabs.map((t) => (
        <button
          key={t.id}
          ref={(el) => {
            if (el) {
              buttons.current.set(t.id, el);
            }
          }}
          type="button"
          role="tab"
          id={tabId(t.id)}
          aria-selected={t.id === selected}
          aria-controls={panelId(t.id)}
          tabIndex={t.id === selected ? 0 : -1}
          className={styles.tab}
          onClick={() => {
            onSelect(t.id);
          }}
          onKeyDown={(e) => {
            move(e, t.id);
          }}
        >
          {t.label}
        </button>
      ))}
    </div>
  );
}

// neighbour is the tab step places from `from`, wrapping around the ends.
function neighbour<Id extends string>(tabs: readonly Tab<Id>[], from: Id, step: number): Tab<Id> {
  const i = tabs.findIndex((t) => t.id === from);
  const next = tabs[(i + step + tabs.length) % tabs.length];
  return next ?? tabs[i] ?? { id: from, label: "" };
}

type PanelProps = {
  id: string; // the id of the tab that controls it
  selected: boolean;
  children: ReactNode;
};

// TabPanel is one tab's panel. Every panel stays in the page, so each tab
// controls one that exists; only the selected one is shown, and only it
// renders its content (a tab's content is built when the tab is opened).
export function TabPanel({ id, selected, children }: PanelProps) {
  return (
    <div
      role="tabpanel"
      id={panelId(id)}
      aria-labelledby={tabId(id)}
      tabIndex={0}
      hidden={!selected}
    >
      {selected && children}
    </div>
  );
}

function tabId(id: string): string {
  return `tab-${id}`;
}

function panelId(id: string): string {
  return `panel-${id}`;
}
