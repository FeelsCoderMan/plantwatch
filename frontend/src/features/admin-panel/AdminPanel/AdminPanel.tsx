import { useCallback, useEffect, useState } from "react";
import { usersMessage } from "@/api/errorMessages";
import { asError, BackendErrorAnswer } from "@/api/errors";
import type { Catalog, HistoryEntry, UserAccount } from "@/api/schema";
import { fetchCatalog, fetchHistory, fetchUser, fetchUsers, saveCapabilities } from "@/api/users";
import { OverwriteQuestion } from "@/components/OverwriteQuestion/OverwriteQuestion";
import { OVERWRITE_TEXT } from "@/components/constants";
import { AddUser } from "@/features/admin-panel/AddUser/AddUser";
import { inCatalogOrder } from "@/features/admin-panel/catalog";
import {
  ADMIN_TEXT,
  CAPABILITIES_CHANGED,
  CAPABILITY_CHANGE_KINDS,
} from "@/features/admin-panel/constants";
import { capabilitiesSummary, changedBy, overwriteTitle } from "@/features/admin-panel/describe";
import { PermitBoard } from "@/features/admin-panel/PermitBoard/PermitBoard";
import { SaveBar } from "@/features/admin-panel/SaveBar/SaveBar";
import {
  changeCount,
  changesInOrder,
  NOTHING_STAGED,
  rebased,
  toggle,
  wantedFor,
  withEntry,
  without,
  withoutSaved,
  withWanted,
  type Change,
  type Staged,
} from "@/features/admin-panel/staging";
import { UserBlocks } from "@/features/admin-panel/UserBlocks/UserBlocks";
import { UserDialog } from "@/features/admin-panel/UserDialog/UserDialog";
import { useMatches } from "@/hooks/useMatches";
import { BELOW_TABLET } from "@/lib/constants";
import styles from "@/features/admin-panel/AdminPanel/AdminPanel.module.css";

type Props = {
  me: string; // the signed-in username
  canEdit: boolean; // write:users
  requestTimeoutMs: number;
  onUnsavedChange: (count: number) => void; // how many changes aren't saved
};

// AdminPanel is the users and what each may do, read from the identity
// service when the tab is opened. With write:users, clicks are staged until
// Save changes, which saves each changed user on their own; a user whose
// save failed stays staged with the reason on their row, and one someone
// else changed meanwhile is asked about, as Fan control asks.
export function AdminPanel({ me, canEdit, requestTimeoutMs, onUnsavedChange }: Props) {
  const [catalog, setCatalog] = useState<Catalog>();
  const [users, setUsers] = useState<UserAccount[]>([]);
  const [problem, setProblem] = useState<Error>();
  const [staged, setStaged] = useState<Staged>(NOTHING_STAGED);
  const [rowProblems, setRowProblems] = useState<ReadonlyMap<string, string>>(new Map());
  const [saving, setSaving] = useState(false);
  const [asking, setAsking] = useState<Asking>(); // the overwrite question being asked
  const [adding, setAdding] = useState(false); // the Add user dialog is open
  const [open, setOpen] = useState<string>(); // whose User dialog is open
  const narrow = useMatches(BELOW_TABLET); // the board doesn't fit: one block per user

  // reload reads the users again; the staged changes stay over them.
  const reload = useCallback(async () => {
    const fresh = await fetchUsers(requestTimeoutMs);
    setUsers(fresh);
    setStaged((s) => rebased(s, fresh));
    setProblem(undefined);
  }, [requestTimeoutMs]);

  // refresh reloads, saying a failure at the top of the panel.
  const refresh = useCallback(async () => {
    try {
      await reload();
    } catch (e) {
      setProblem(asError(e));
    }
  }, [reload]);

  useEffect(() => {
    let current = true;
    Promise.all([fetchCatalog(requestTimeoutMs), fetchUsers(requestTimeoutMs)])
      .then(([c, u]) => {
        if (current) {
          setCatalog(c);
          setUsers(u);
        }
      })
      .catch((e: unknown) => {
        if (current) {
          setProblem(asError(e));
        }
      });
    return () => {
      current = false;
    };
  }, [requestTimeoutMs]);

  const count = changeCount(staged, users);
  const opened = users.find((u) => u.username === open);
  useEffect(() => {
    onUnsavedChange(count);
  }, [count, onUnsavedChange]);

  // openUser opens a user's dialog, reading the users again so it's current.
  function openUser(user: UserAccount) {
    setOpen(user.username);
    void refresh();
  }

  // save saves each change in turn. A saved one leaves the staging (unless
  // the user was changed again meanwhile); a failed one stays, its reason on
  // the row; one someone else changed meanwhile is asked about afterwards,
  // one user at a time. Other users' reasons stay as they were.
  async function save(changes: Change[], order: Catalog) {
    setSaving(true);
    const changedMeanwhile: Change[] = [];
    for (const change of changes) {
      try {
        const saved = await send(change, change.entry.basedOn, order);
        showSaved(saved);
        setStaged((s) => withoutSaved(s, change, saved));
        setRowProblems((p) => withoutKey(p, change.username));
      } catch (e) {
        if (isChangedMeanwhile(e)) {
          changedMeanwhile.push(change);
        } else {
          sayOnRow(change.username, e);
        }
      }
    }
    await settle(changedMeanwhile);
  }

  async function send(change: Change, basedOn: number, order: Catalog): Promise<UserAccount> {
    const capabilities = inCatalogOrder(order, change.entry.wanted);
    return saveCapabilities(change.username, capabilities, basedOn, requestTimeoutMs);
  }

  // showSaved puts a user as just saved on the board, before the users are read again.
  function showSaved(saved: UserAccount) {
    setUsers((all) => all.map((u) => (u.username === saved.username ? saved : u)));
  }

  function sayOnRow(username: string, error: unknown) {
    setRowProblems((p) => new Map(p).set(username, usersMessage(asError(error), "manage")));
  }

  // settle asks about the first of queue, or, with none left, reads the
  // users again and ends the save.
  async function settle(queue: Change[]) {
    const [next, ...rest] = queue;
    if (next) {
      try {
        setAsking(await askAbout(next, rest, requestTimeoutMs));
        return;
      } catch (e) {
        setProblem(asError(e));
      }
    }
    setAsking(undefined);
    await refresh();
    setSaving(false);
  }

  async function saveMine({ mine, theirs, rest }: Asking, order: Catalog) {
    try {
      const saved = await send(mine, theirs.version, order);
      showSaved(saved);
      setStaged((s) => withoutSaved(s, mine, saved));
    } catch (e) {
      sayOnRow(mine.username, e);
    }
    await settle(rest);
  }

  // addCapabilities stages step 2 of Add user on the new user's row and
  // saves it as the board saves any change.
  async function addCapabilities(user: UserAccount, wanted: ReadonlySet<string>, order: Catalog) {
    setAdding(false);
    await refresh();
    if (isNothing(wanted)) {
      return; // nothing chosen: the user stays holding nothing
    }
    const change: Change = { username: user.username, entry: { wanted, basedOn: user.version } };
    setStaged((s) => withEntry(s, user.username, change.entry));
    await save([change], order);
  }

  return (
    <section aria-label={ADMIN_TEXT.panel} className={styles.panel}>
      {problem && (
        <p role="alert" className={styles.problem}>
          {usersMessage(problem, "see")}
        </p>
      )}
      {canEdit && (
        <div className={styles.toolbar}>
          <button
            type="button"
            className={styles.add}
            onClick={() => {
              setAdding(true);
            }}
          >
            {ADMIN_TEXT.addUser}
          </button>
        </div>
      )}
      {catalog && narrow && (
        <UserBlocks
          catalog={catalog}
          users={users}
          me={me}
          staged={staged}
          problems={rowProblems}
          onOpen={openUser}
        />
      )}
      {catalog && !narrow && (
        <PermitBoard
          catalog={catalog}
          users={users}
          me={me}
          staged={staged}
          canEdit={canEdit}
          problems={rowProblems}
          onToggle={(user, capability) => {
            setStaged((s) => toggle(s, user, capability));
          }}
          onOpen={openUser}
        />
      )}
      {!catalog && !problem && <p className={styles.loading}>{ADMIN_TEXT.loading}</p>}
      {catalog && opened && (
        <UserDialog
          catalog={catalog}
          user={opened}
          wanted={wantedFor(staged, opened)}
          staged={staged.has(opened.username)}
          me={me}
          canEdit={canEdit}
          requestTimeoutMs={requestTimeoutMs}
          onStage={(wanted) => {
            setStaged((s) => withWanted(s, opened, wanted));
          }}
          onSave={() => {
            setOpen(undefined);
            const mine = changesInOrder(staged, [opened]);
            void save(mine, catalog);
          }}
          onAccountChanged={() => void refresh()}
          onClose={() => {
            setOpen(undefined);
          }}
        />
      )}
      {catalog && adding && (
        <AddUser
          catalog={catalog}
          requestTimeoutMs={requestTimeoutMs}
          onChosen={(user, wanted) => void addCapabilities(user, wanted, catalog)}
          onDone={() => {
            setAdding(false);
            void refresh();
          }}
        />
      )}
      {catalog && asking && (
        <OverwriteQuestion
          title={overwriteTitle(asking.mine.username)}
          changedBy={asking.changedBy}
          theirs={capabilitiesSummary(catalog, asking.theirs.capabilities)}
          mine={capabilitiesSummary(catalog, [...asking.mine.entry.wanted])}
          onSaveMine={() => void saveMine(asking, catalog)}
          onKeepTheirs={() => {
            setStaged((s) => without(s, asking.mine.username));
            void settle(asking.rest);
          }}
          onBack={() => {
            setAsking(undefined);
            setSaving(false);
            void refresh();
          }}
        />
      )}
      {catalog && count > 0 && (
        <SaveBar
          count={count}
          saving={saving}
          onDiscard={() => {
            setStaged(NOTHING_STAGED);
            setRowProblems(new Map());
          }}
          onSave={() => void save(changesInOrder(staged, users), catalog)}
        />
      )}
    </section>
  );
}

// Asking is the overwrite question for one user: my change, the user as
// saved now, who changed them and when, and the users still to ask about.
type Asking = { mine: Change; theirs: UserAccount; changedBy: string; rest: Change[] };

// askAbout reads what someone else saved for mine's user, and who changed
// their capabilities last (not whoever last touched the account).
async function askAbout(mine: Change, rest: Change[], timeoutMs: number): Promise<Asking> {
  const [theirs, history] = await Promise.all([
    fetchUser(mine.username, timeoutMs),
    fetchHistory(mine.username, timeoutMs),
  ]);
  const latest = history.find(isCapabilityChange);
  return { mine, theirs, changedBy: changedBy(latest, OVERWRITE_TEXT.someone), rest };
}

// isCapabilityChange reports whether a history entry granted or revoked a capability.
function isCapabilityChange(entry: HistoryEntry): boolean {
  return (CAPABILITY_CHANGE_KINDS as readonly string[]).includes(entry.kind);
}

// isChangedMeanwhile reports whether a save was refused because someone
// else changed the user since the version it was based on.
function isChangedMeanwhile(error: unknown): boolean {
  return error instanceof BackendErrorAnswer && error.codes.includes(CAPABILITIES_CHANGED);
}

// withoutKey is map without key's entry.
function withoutKey(map: ReadonlyMap<string, string>, key: string): ReadonlyMap<string, string> {
  const next = new Map(map);
  next.delete(key);
  return next;
}

// isNothing reports whether a set of capabilities is empty.
function isNothing(set: ReadonlySet<string>): boolean {
  return set.size === 0;
}
