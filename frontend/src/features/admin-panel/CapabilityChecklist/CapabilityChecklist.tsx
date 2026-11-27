import type { Catalog } from "@/api/schema";
import { groupsOf } from "@/features/admin-panel/catalog";
import { GROUP_NAMES } from "@/features/admin-panel/constants";
import { toggled } from "@/features/admin-panel/staging";
import styles from "@/features/admin-panel/CapabilityChecklist/CapabilityChecklist.module.css";

type Props = {
  catalog: Catalog;
  checked: ReadonlySet<string>;
  disabled?: (capability: string) => boolean; // a box that can't change here
  describedBy?: (capability: string) => string | undefined; // why it can't
  onChange: (checked: ReadonlySet<string>) => void;
};

// CapabilityChecklist is every capability as a checkbox with its plain
// label, grouped as the board is (See, Control, Users).
export function CapabilityChecklist({ catalog, checked, disabled, describedBy, onChange }: Props) {
  return (
    <div className={styles.groups}>
      {groupsOf(catalog).map(({ group, entries }) => (
        <fieldset key={group} className={styles.group}>
          <legend className={styles.legend}>{GROUP_NAMES[group]}</legend>
          {entries.map((c) => (
            <label key={c.capability} className={styles.item}>
              <input
                type="checkbox"
                checked={checked.has(c.capability)}
                disabled={disabled?.(c.capability)}
                aria-describedby={describedBy?.(c.capability)}
                onChange={() => {
                  onChange(toggled(checked, c.capability));
                }}
              />
              {c.label}
            </label>
          ))}
        </fieldset>
      ))}
    </div>
  );
}
