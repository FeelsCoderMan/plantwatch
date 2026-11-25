import styles from "@/features/session/SignedInAs/SignedInAs.module.css";

type Props = {
  username: string;
  onSignOut: () => void;
};

// SignedInAs says who is signed in and offers to sign out.
export function SignedInAs({ username, onSignOut }: Props) {
  return (
    <p className={styles.line}>
      <span>Signed in as {username}</span>
      <button type="button" onClick={onSignOut} className={styles.button}>
        Sign out
      </button>
    </p>
  );
}
