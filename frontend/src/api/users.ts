import { HISTORY_PAGE, USER_PATHS, USERS_CATALOG_PATH, USERS_PATH } from "@/api/constants";
import { getValidated, postNoAnswer, postValidated, putValidated } from "@/api/http";
import {
  catalogJson,
  historyJson,
  userAccountJson,
  userAccountsJson,
  type Catalog,
  type HistoryEntry,
  type UserAccount,
} from "@/api/schema";

// The Admin panel's requests to the identity service. Every one is checked
// there against the caller's grants now: a 403 means they were taken away.

// fetchCatalog asks what can be granted, and the presets.
export async function fetchCatalog(timeoutMs: number): Promise<Catalog> {
  return getValidated(USERS_CATALOG_PATH, catalogJson, timeoutMs);
}

// fetchUsers asks for every user, by username.
export async function fetchUsers(timeoutMs: number): Promise<UserAccount[]> {
  return getValidated(USERS_PATH, userAccountsJson, timeoutMs);
}

// fetchUser asks for one user as saved now (after someone else's change).
export async function fetchUser(username: string, timeoutMs: number): Promise<UserAccount> {
  return getValidated(userPath(username), userAccountJson, timeoutMs);
}

// createUser creates a user holding nothing yet (step 1 of Add user).
export async function createUser(
  username: string,
  password: string,
  timeoutMs: number,
): Promise<UserAccount> {
  return postValidated(USERS_PATH, { username, password }, userAccountJson, timeoutMs);
}

// saveCapabilities saves what a user holds, based on the version the editor
// began from; someone else's change since then is a 409 capabilities_changed.
export async function saveCapabilities(
  username: string,
  capabilities: string[],
  basedOn: number,
  timeoutMs: number,
): Promise<UserAccount> {
  const body = { capabilities, version: basedOn };
  return putValidated(
    userPath(username, USER_PATHS.capabilities),
    body,
    userAccountJson,
    timeoutMs,
  );
}

// resetPassword sets a new password; the user's sessions end.
export async function resetPassword(
  username: string,
  password: string,
  timeoutMs: number,
): Promise<void> {
  await postNoAnswer(userPath(username, USER_PATHS.password), { password }, timeoutMs);
}

// setActive deactivates or reactivates a user's account.
export async function setActive(
  username: string,
  active: boolean,
  timeoutMs: number,
): Promise<UserAccount> {
  const action = active ? USER_PATHS.reactivate : USER_PATHS.deactivate;
  return postValidated(userPath(username, action), {}, userAccountJson, timeoutMs);
}

// fetchHistory asks for a page of a user's history, newest first: the
// newest, or those older than before (the last entry's cursor).
export async function fetchHistory(
  username: string,
  timeoutMs: number,
  before?: string,
): Promise<HistoryEntry[]> {
  const query = new URLSearchParams({ limit: String(HISTORY_PAGE) });
  if (before !== undefined) {
    query.set("before", before);
  }
  return getValidated(
    `${userPath(username, USER_PATHS.history)}?${query.toString()}`,
    historyJson,
    timeoutMs,
  );
}

// userPath is a user's own path, or one of USER_PATHS under it.
function userPath(username: string, sub?: string): string {
  const own = `${USERS_PATH}/${encodeURIComponent(username)}`;
  return sub === undefined ? own : `${own}/${sub}`;
}
