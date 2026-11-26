// What the console header says to whoever is signed in.
export const WELCOME_TEXT = {
  greeting: (username: string) => `Welcome, ${username}`,
  signOut: "Sign out",
} as const;
