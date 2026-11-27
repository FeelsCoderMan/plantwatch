import type { UserAccount } from "@/api/schema";

// Staged is the Admin panel's unsaved changes: for each user changed, the
// capabilities wanted and the version they were changed from (the save is
// based on it, so someone else's change since is caught). A user whose
// wanted set equals what they hold has no entry.
export type Staged = ReadonlyMap<string, StagedUser>;

export type StagedUser = { wanted: ReadonlySet<string>; basedOn: number };

export const NOTHING_STAGED: Staged = new Map();

// wantedFor is what user would hold once saved: staged, or held now.
export function wantedFor(staged: Staged, user: UserAccount): ReadonlySet<string> {
  return staged.get(user.username)?.wanted ?? new Set(user.capabilities);
}

// isStaged reports whether capability's square for user differs from what they hold.
export function isStaged(staged: Staged, user: UserAccount, capability: string): boolean {
  return wantedFor(staged, user).has(capability) !== user.capabilities.includes(capability);
}

// toggle stages capability on or off for user; back to what they hold, it unstages.
export function toggle(staged: Staged, user: UserAccount, capability: string): Staged {
  return withWanted(staged, user, toggled(wantedFor(staged, user), capability));
}

// toggled is set with capability added, or removed if it was there.
export function toggled(set: ReadonlySet<string>, capability: string): ReadonlySet<string> {
  const next = new Set(set);
  if (next.has(capability)) {
    next.delete(capability);
  } else {
    next.add(capability);
  }
  return next;
}

// withWanted stages wanted as user's whole set.
export function withWanted(staged: Staged, user: UserAccount, wanted: ReadonlySet<string>): Staged {
  const next = new Map(staged);
  if (isSameSet(wanted, user.capabilities)) {
    next.delete(user.username);
  } else {
    const basedOn = staged.get(user.username)?.basedOn ?? user.version;
    next.set(user.username, { wanted, basedOn });
  }
  return next;
}

// Change is one user's staged change, as sent: the staged entry itself (a
// save leaves the staging only if that entry is still the one staged, so a
// click made meanwhile survives), and the user's name.
export type Change = { username: string; entry: StagedUser };

// changesInOrder is every staged change in board order (users as listed).
export function changesInOrder(staged: Staged, users: readonly UserAccount[]): Change[] {
  return users.flatMap((user) => {
    const entry = staged.get(user.username);
    return entry ? [{ username: user.username, entry }] : [];
  });
}

// withEntry stages entry as username's change.
export function withEntry(staged: Staged, username: string, entry: StagedUser): Staged {
  return new Map(staged).set(username, entry);
}

// withoutSaved drops a saved change. If the user was changed again since it
// was sent, the newer change stays staged, now based on the version just
// saved: that save was ours, not someone else's.
export function withoutSaved(staged: Staged, change: Change, saved: UserAccount): Staged {
  const now = staged.get(change.username);
  if (now === change.entry || now === undefined) {
    return without(staged, change.username);
  }
  return withEntry(staged, change.username, { ...now, basedOn: saved.version });
}

// without drops user's staged changes.
export function without(staged: Staged, username: string): Staged {
  const next = new Map(staged);
  next.delete(username);
  return next;
}

// rebased keeps the staged changes over freshly read users: each keeps the
// version it began from; one that now matches what the user holds is gone.
export function rebased(staged: Staged, users: readonly UserAccount[]): Staged {
  const next = new Map<string, StagedUser>();
  for (const user of users) {
    const mine = staged.get(user.username);
    if (mine && !isSameSet(mine.wanted, user.capabilities)) {
      next.set(user.username, mine);
    }
  }
  return next;
}

// changeCount is how many squares differ from what their users hold.
export function changeCount(staged: Staged, users: readonly UserAccount[]): number {
  let count = 0;
  for (const user of users) {
    const wanted = staged.get(user.username)?.wanted;
    if (wanted) {
      count += symmetricDifference(wanted, user.capabilities);
    }
  }
  return count;
}

function isSameSet(a: ReadonlySet<string>, b: readonly string[]): boolean {
  return symmetricDifference(a, b) === 0;
}

function symmetricDifference(a: ReadonlySet<string>, b: readonly string[]): number {
  const held = new Set(b);
  let n = 0;
  for (const c of a) {
    if (!held.has(c)) {
      n++;
    }
  }
  for (const c of held) {
    if (!a.has(c)) {
      n++;
    }
  }
  return n;
}
