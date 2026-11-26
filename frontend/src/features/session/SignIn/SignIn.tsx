import { useState, type SubmitEvent } from "react";
import { APP_TITLE } from "@/lib/constants";
import { asError } from "@/api/errors";
import { signInMessage } from "@/api/errorMessages";
import type { Session } from "@/api/schema";
import { signIn } from "@/api/session";
import styles from "@/features/session/SignIn/SignIn.module.css";

type Props = {
  onSignedIn: (session: Session) => void;
  notice: string | undefined; // why the operator is here, e.g. an ended session
  problem: string | undefined; // a failure already known, e.g. the server was unreachable
  requestTimeoutMs: number;
};

// SignIn is the signed-out screen: a card centred on the page with the
// console's title and a username and password. A refusal is one line that
// names neither field, so it never says whether an account exists.
export function SignIn({ onSignedIn, notice, problem, requestTimeoutMs }: Props) {
  const [failure, setFailure] = useState<string | undefined>(problem);
  const [busy, setBusy] = useState(false);

  async function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    setBusy(true);
    try {
      onSignedIn(
        await signIn(fieldText(form, "username"), fieldText(form, "password"), requestTimeoutMs),
      );
    } catch (error) {
      setFailure(signInMessage(asError(error)));
      setBusy(false);
    }
  }

  return (
    <main className={styles.screen}>
      <form className={styles.card} aria-label="Sign in" onSubmit={(e) => void submit(e)}>
        <h1 className={styles.title}>{APP_TITLE}</h1>
        {notice && <p className={styles.notice}>{notice}</p>}
        <label className={styles.field}>
          Username
          <input name="username" autoComplete="username" required className={styles.input} />
        </label>
        <label className={styles.field}>
          Password
          <input
            name="password"
            type="password"
            autoComplete="current-password"
            required
            className={styles.input}
          />
        </label>
        <button type="submit" disabled={busy} className={styles.button}>
          Sign in
        </button>
        {failure && (
          <p role="alert" className={styles.failure}>
            {failure}
          </p>
        )}
      </form>
    </main>
  );
}

// fieldText is a form field's text ("" when absent).
function fieldText(form: FormData, name: string): string {
  const value = form.get(name);
  return typeof value === "string" ? value : "";
}
