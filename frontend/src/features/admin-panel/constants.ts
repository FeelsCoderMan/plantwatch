// What the Admin panel says.
export const ADMIN_TEXT = {
  panel: "Admin panel",
  board: "Who may do what",
  you: " (you)",
  deactivated: "Deactivated",
  loading: "Loading users…",
  unsaved: "Unsaved changes",
  notSaved: "Not saved yet.",
  ownManagement: "You can't remove your own Manage users.",
  change: "unsaved change",
  changes: "unsaved changes",
  discard: "Discard",
  keepEditing: "Keep editing",
  save: "Save changes",
  saving: "Saving…",
  addUser: "Add user",
  nothing: "Nothing",
  changedIt: "changed it",
  at: "at",
  wasChanged: "was changed while you were editing",
  username: "Username",
  password: "Password",
  newPassword: "New password",
  showPassword: "Show password",
  passwordRules:
    "At least 8 characters, not only numbers, not a common password, and not close to the username.",
  createUser: "Create user",
  creating: "Creating…",
  capabilitiesFor: "Capabilities for",
  presets: "Start from",
  saveCapabilities: "Save capabilities",
  notNow: "Not now",
  cancel: "Cancel",
  user: "User:",
  account: "Account",
  resetPassword: "Reset password",
  passwordReset: "Password reset.",
  signedOutSoon: "will be signed out within 5 minutes.",
  deactivate: "Deactivate",
  reactivate: "Reactivate",
  deactivateMeans: "They'll be signed out within 5 minutes and can't sign in until reactivated.",
  cantDeactivateSelf: "You can't deactivate yourself.",
} as const;

// The error code for a save based on capabilities someone has since changed.
export const CAPABILITIES_CHANGED = "capabilities_changed";

// The group names over the board's columns, in order.
export const GROUP_NAMES = {
  see: "See",
  control: "Control",
  users: "Users",
} as const;

// The board's short column names, by capability; the catalog's own label
// (e.g. "Switch relays") names each square for screen readers and in the
// User dialog. A capability without one here shows the catalog's label.
export const COLUMN_NAMES: Readonly<Record<string, string>> = {
  "read:sensor": "Sensor",
  "read:relay": "Relays",
  "read:thermocouple": "Thermocouple",
  "read:fan_speed": "Fan speed",
  "read:events": "Events",
  "read:device_status": "Device status",
  "write:relay": "Relays",
  "write:fan_speed": "Fan speed",
  "write:thresholds": "Fan control",
  "write:reset": "Reset",
  "read:users": "View users",
  "write:users": "Manage users",
};

// The capability that lets a user manage users: nobody removes their own.
export const MANAGE_USERS = "write:users";

// The history entry kinds this console puts into words (the API's names).
export const HISTORY_KINDS = {
  created: "created",
  granted: "granted",
  revoked: "revoked",
  deactivated: "deactivated",
  reactivated: "reactivated",
  passwordReset: "password_reset",
} as const;

// How a history line says what happened, after who did it.
export const HISTORY_TEXT = {
  created: "created this account",
  granted: "granted",
  revoked: "revoked",
  deactivated: "deactivated this account",
  reactivated: "reactivated this account",
  passwordReset: "reset the password",
  noOne: "Set up at install", // no one: the seed, when the platform was installed
  unrecognised: "An account change this console doesn't recognise",
  and: "and",
  heading: "History",
  showOlder: "Show older",
  empty: "Nothing has changed yet.",
} as const;

// The history kinds that change what a user holds (who did it is who the
// overwrite question names).
export const CAPABILITY_CHANGE_KINDS = [HISTORY_KINDS.granted, HISTORY_KINDS.revoked] as const;
