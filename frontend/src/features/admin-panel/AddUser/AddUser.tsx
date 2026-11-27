import { useId, useState, type SubmitEvent } from "react";
import { accountFieldMessage, usersMessage } from "@/api/errorMessages";
import { asError, BackendErrorAnswer } from "@/api/errors";
import type { Catalog, UserAccount } from "@/api/schema";
import { createUser } from "@/api/users";
import { Dialog } from "@/components/Dialog/Dialog";
import { CapabilityChecklist } from "@/features/admin-panel/CapabilityChecklist/CapabilityChecklist";
import { ADMIN_TEXT } from "@/features/admin-panel/constants";
import { hasAny } from "@/features/admin-panel/describe";
import { PasswordField } from "@/features/admin-panel/PasswordField/PasswordField";
import styles from "@/features/admin-panel/AddUser/AddUser.module.css";

type Props = {
  catalog: Catalog;
  requestTimeoutMs: number;
  onChosen: (user: UserAccount, wanted: ReadonlySet<string>) => void; // step 2 saved
  onDone: () => void; // closed without choosing: the board reads the users again
};

// AddUser creates a user in two steps. Step 1, a username and password,
// creates them holding nothing; step 2 chooses what they may do, where a
// preset only fills the boxes, and hands the choice to the board, which
// saves it as it saves any change (asking if someone else changed them
// meanwhile). Leaving after step 1 keeps the user, holding nothing.
export function AddUser({ catalog, requestTimeoutMs, onChosen, onDone }: Props) {
  const [created, setCreated] = useState<UserAccount>();
  return created ? (
    <ChooseCapabilities
      catalog={catalog}
      user={created}
      onChosen={(wanted) => {
        onChosen(created, wanted);
      }}
      onDone={onDone}
    />
  ) : (
    <CreateUser requestTimeoutMs={requestTimeoutMs} onCreated={setCreated} onCancel={onDone} />
  );
}

type CreateProps = {
  requestTimeoutMs: number;
  onCreated: (user: UserAccount) => void;
  onCancel: () => void;
};

// CreateUser is step 1: the username and password.
function CreateUser({ requestTimeoutMs, onCreated, onCancel }: CreateProps) {
  const id = useId();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [refused, setRefused] = useState<Refused>(NOT_REFUSED);
  const [busy, setBusy] = useState(false);
  const usernameRefused = hasAny(refused.username);

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    setBusy(true);
    try {
      onCreated(await createUser(username, password, requestTimeoutMs));
    } catch (e) {
      setRefused(refusal(asError(e)));
      setBusy(false);
    }
  }

  return (
    <Dialog title={ADMIN_TEXT.addUser} onClose={onCancel} narrow>
      <form className={styles.form} onSubmit={(e) => void submit(e)} noValidate>
        <div className={styles.field}>
          <label htmlFor={`${id}-username`} className={styles.label}>
            {ADMIN_TEXT.username}
          </label>
          <input
            id={`${id}-username`}
            autoComplete="off"
            value={username}
            aria-invalid={usernameRefused || undefined}
            aria-describedby={usernameRefused ? `${id}-username-problem` : undefined}
            onChange={(e) => {
              setUsername(e.target.value);
            }}
          />
          {usernameRefused && (
            <p id={`${id}-username-problem`} className={styles.problem}>
              {refused.username.join(" ")}
            </p>
          )}
        </div>
        <PasswordField
          label={ADMIN_TEXT.password}
          value={password}
          problems={refused.password}
          onChange={setPassword}
        />
        {refused.other && (
          <p role="alert" className={styles.problem}>
            {refused.other}
          </p>
        )}
        <div className={styles.actions}>
          <button type="button" className={styles.secondary} onClick={onCancel}>
            {ADMIN_TEXT.cancel}
          </button>
          <button type="submit" className={styles.primary} disabled={busy}>
            {busy ? ADMIN_TEXT.creating : ADMIN_TEXT.createUser}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

type ChooseProps = {
  catalog: Catalog;
  user: UserAccount; // just created, holding nothing
  onChosen: (wanted: ReadonlySet<string>) => void;
  onDone: () => void;
};

// ChooseCapabilities is step 2: what the new user may do.
function ChooseCapabilities({ catalog, user, onChosen, onDone }: ChooseProps) {
  const [checked, setChecked] = useState<ReadonlySet<string>>(new Set());

  function submit(event: SubmitEvent) {
    event.preventDefault();
    onChosen(checked);
  }

  return (
    <Dialog title={`${ADMIN_TEXT.capabilitiesFor} ${user.username}`} onClose={onDone}>
      <form className={styles.form} onSubmit={submit} noValidate>
        <div className={styles.presets} role="group" aria-label={ADMIN_TEXT.presets}>
          <span className={styles.label}>{ADMIN_TEXT.presets}</span>
          {catalog.presets.map((p) => (
            <button
              key={p.id}
              type="button"
              className={styles.secondary}
              onClick={() => {
                setChecked(new Set(p.capabilities));
              }}
            >
              {p.label}
            </button>
          ))}
        </div>
        <CapabilityChecklist catalog={catalog} checked={checked} onChange={setChecked} />
        <div className={styles.actions}>
          <button type="button" className={styles.secondary} onClick={onDone}>
            {ADMIN_TEXT.notNow}
          </button>
          <button type="submit" className={styles.primary}>
            {ADMIN_TEXT.saveCapabilities}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

// Refused is why step 1 was refused: per field, or otherwise.
type Refused = { username: string[]; password: string[]; other?: string };

const NOT_REFUSED: Refused = { username: [], password: [] };

// refusal sorts a failed create into its fields' reasons, in words.
function refusal(error: Error): Refused {
  const problems = error instanceof BackendErrorAnswer ? error.problems : [];
  const about = (field: string) =>
    problems.filter((p) => p.field === field).map((p) => accountFieldMessage(p.code));
  const username = about("username");
  const password = about("password");
  if (hasAny(username) || hasAny(password)) {
    return { username, password };
  }
  return { username, password, other: usersMessage(error, "manage") };
}
