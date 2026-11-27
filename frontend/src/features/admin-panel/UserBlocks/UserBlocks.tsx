import type { Catalog, UserAccount } from "@/api/schema";
import { groupsOf } from "@/features/admin-panel/catalog";
import { ADMIN_TEXT, COLUMN_NAMES, GROUP_NAMES } from "@/features/admin-panel/constants";
import { listOrNothing } from "@/features/admin-panel/describe";
import { isMe } from "@/features/admin-panel/rules";
import { wantedFor, type Staged } from "@/features/admin-panel/staging";
import styles from "@/features/admin-panel/UserBlocks/UserBlocks.module.css";

type Props = {
  catalog: Catalog;
  users: UserAccount[];
  me: string;
  staged: Staged;
  problems: ReadonlyMap<string, string>;
  onOpen: (user: UserAccount) => void;
};

// UserBlocks is the board where it doesn't fit (below tablet width): each
// user a block of what they hold, grouped as the board is. Changes are made
// in the user's dialog.
export function UserBlocks({ catalog, users, me, staged, problems, onOpen }: Props) {
  const groups = groupsOf(catalog);
  return (
    <div className={styles.blocks}>
      {users.map((u) => {
        const held = wantedFor(staged, u);
        return (
          <section
            key={u.username}
            aria-label={u.username}
            className={styles.block}
            data-inactive={!u.active || undefined}
          >
            <h3 className={styles.name}>
              <button
                type="button"
                className={styles.open}
                onClick={() => {
                  onOpen(u);
                }}
              >
                {u.username}
              </button>
              {isMe(u.username, me) && ADMIN_TEXT.you}
              {!u.active && <span className={styles.note}> {ADMIN_TEXT.deactivated}</span>}
            </h3>
            {problems.has(u.username) && (
              <p role="alert" className={styles.problem}>
                {problems.get(u.username)}
              </p>
            )}
            {groups.map(({ group, entries }) => {
              const names = entries
                .filter((c) => held.has(c.capability))
                .map((c) => COLUMN_NAMES[c.capability] ?? c.label);
              return (
                <div
                  key={group}
                  role="group"
                  aria-label={GROUP_NAMES[group]}
                  className={styles.group}
                >
                  <span className={styles.groupName}>{GROUP_NAMES[group]}</span>
                  <span>{listOrNothing(names)}</span>
                </div>
              );
            })}
          </section>
        );
      })}
    </div>
  );
}
