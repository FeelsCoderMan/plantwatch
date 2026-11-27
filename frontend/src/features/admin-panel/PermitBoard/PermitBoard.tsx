import { useId } from "react";
import type { Catalog, UserAccount } from "@/api/schema";
import { groupsOf } from "@/features/admin-panel/catalog";
import { ADMIN_TEXT, COLUMN_NAMES, GROUP_NAMES } from "@/features/admin-panel/constants";
import { isMe, isOwnManagement } from "@/features/admin-panel/rules";
import { isStaged, wantedFor, type Staged } from "@/features/admin-panel/staging";
import styles from "@/features/admin-panel/PermitBoard/PermitBoard.module.css";

type Props = {
  catalog: Catalog;
  users: UserAccount[];
  me: string; // the signed-in username, marked "(you)"
  staged: Staged;
  canEdit: boolean; // write:users: squares toggle
  problems: ReadonlyMap<string, string>; // why a user's last save failed, by username
  onToggle: (user: UserAccount, capability: string) => void;
  onOpen: (user: UserAccount) => void; // the user's dialog
};

// PermitBoard is who may do what, at a glance: a row per user, a column per
// capability in its group (See, Control, Users). A held capability is a
// solid square, one not held an empty outline, an unsaved change a dashed
// ring; a deactivated user's row is greyed and says so. Your own Manage
// users can't be taken away here, and the board says why.
export function PermitBoard({
  catalog,
  users,
  me,
  staged,
  canEdit,
  problems,
  onToggle,
  onOpen,
}: Props) {
  const groups = groupsOf(catalog);
  const notSavedId = useId();
  const ownId = useId();
  return (
    <div className={styles.scroller}>
      <table aria-label={ADMIN_TEXT.board} className={styles.board}>
        <thead>
          <tr>
            <td />
            {groups.map((g) => (
              <th
                key={g.group}
                scope="colgroup"
                colSpan={g.entries.length}
                className={styles.group}
              >
                {GROUP_NAMES[g.group]}
              </th>
            ))}
          </tr>
          <tr>
            <td />
            {catalog.capabilities.map((c) => (
              <th key={c.capability} scope="col" className={styles.column} data-group={c.group}>
                {COLUMN_NAMES[c.capability] ?? c.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {users.map((u) => (
            <tr key={u.username} data-inactive={!u.active || undefined}>
              <th scope="row" className={styles.name}>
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
                {!u.active && (
                  <>
                    {" "}
                    <span className={styles.note}>{ADMIN_TEXT.deactivated}</span>
                  </>
                )}
                {problems.has(u.username) && (
                  <span role="alert" className={styles.problem}>
                    {problems.get(u.username)}
                  </span>
                )}
              </th>
              {catalog.capabilities.map((c) => {
                const own = isOwnManagement(u.username, c.capability, me);
                const changed = isStaged(staged, u, c.capability);
                return (
                  <td key={c.capability} className={styles.cell} data-group={c.group}>
                    <input
                      type="checkbox"
                      className={styles.mark}
                      aria-label={`${u.username}: ${c.label}`}
                      aria-describedby={own ? ownId : changed ? notSavedId : undefined}
                      data-staged={changed || undefined}
                      checked={wantedFor(staged, u).has(c.capability)}
                      disabled={!canEdit || own}
                      onChange={() => {
                        onToggle(u, c.capability);
                      }}
                    />
                  </td>
                );
              })}
            </tr>
          ))}
        </tbody>
      </table>
      <p hidden id={notSavedId}>
        {ADMIN_TEXT.notSaved}
      </p>
      {canEdit && (
        <p id={ownId} className={styles.note}>
          {ADMIN_TEXT.ownManagement}
        </p>
      )}
    </div>
  );
}
