import { MANAGE_USERS } from "@/features/admin-panel/constants";

// isOwnManagement reports whether capability is the signed-in user's own
// Manage users, which nobody can take from themselves.
export function isOwnManagement(username: string, capability: string, me: string): boolean {
  return username === me && capability === MANAGE_USERS;
}

// isMe reports whether username is the signed-in user.
export function isMe(username: string, me: string): boolean {
  return username === me;
}
