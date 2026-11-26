import { WELCOME_TEXT } from "@/features/session/constants";
import styles from "@/features/session/Welcome/Welcome.module.css";

type Props = {
  username: string;
  onSignOut: () => void;
};

// Welcome greets whoever is signed in, and puts Sign out in the page's
// top-right corner, just left of the theme switch.
export function Welcome({ username, onSignOut }: Props) {
  return (
    <>
      <p className={styles.welcome}>{WELCOME_TEXT.greeting(username)}</p>
      <button type="button" onClick={onSignOut} className={styles.signOut}>
        {WELCOME_TEXT.signOut}
      </button>
    </>
  );
}
