import { useId, useState, type SubmitEvent } from "react";
import { accountFieldMessage, usersMessage } from "@/api/errorMessages";
import { asError, BackendErrorAnswer } from "@/api/errors";
import type { Catalog, UserAccount } from "@/api/schema";
import { resetPassword, setActive } from "@/api/users";
import { Confirm } from "@/components/Confirm/Confirm";
import { Dialog } from "@/components/Dialog/Dialog";
import { CapabilityChecklist } from "@/features/admin-panel/CapabilityChecklist/CapabilityChecklist";
import { ADMIN_TEXT } from "@/features/admin-panel/constants";
import { History } from "@/features/admin-panel/History/History";
import { PasswordField } from "@/features/admin-panel/PasswordField/PasswordField";
import { isMe, isOwnManagement } from "@/features/admin-panel/rules";
import styles from "@/features/admin-panel/UserDialog/UserDialog.module.css";

type Props = {
  catalog: Catalog;
  user: UserAccount; // as last read
  wanted: ReadonlySet<string>; // what the board has staged for them, or what they hold
  staged: boolean; // the user has unsaved changes
  me: string;
  canEdit: boolean; // write:users
  requestTimeoutMs: number;
  onStage: (wanted: ReadonlySet<string>) => void; // into the board's unsaved changes
  onSave: () => void; // saves this user's unsaved changes (the board's save)
  onAccountChanged: () => void; // (de)activated: read the users again
  onClose: () => void;
};

// UserDialog is one user: what they may do (grouped, staged with the board),
// their account (password, active or not) and their history. Without
// write:users it only shows.
export function UserDialog({
  catalog,
  user,
  wanted,
  staged,
  me,
  canEdit,
  requestTimeoutMs,
  onStage,
  onSave,
  onAccountChanged,
  onClose,
}: Props) {
  const ownId = useId();
  const mine = isMe(user.username, me);
  const own = (capability: string) => isOwnManagement(user.username, capability, me);
  const [historyVersion, setHistoryVersion] = useState(0); // read the history again after a change
  return (
    <Dialog title={`${ADMIN_TEXT.user} ${user.username}`} onClose={onClose}>
      <CapabilityChecklist
        catalog={catalog}
        checked={wanted}
        disabled={(c) => !canEdit || own(c)}
        describedBy={(c) => (canEdit && own(c) ? ownId : undefined)}
        onChange={onStage}
      />
      {canEdit && mine && (
        <p id={ownId} className={styles.note}>
          {ADMIN_TEXT.ownManagement}
        </p>
      )}
      {canEdit && (
        <div className={styles.actions}>
          <button type="button" className={styles.primary} disabled={!staged} onClick={onSave}>
            {ADMIN_TEXT.save}
          </button>
        </div>
      )}
      {canEdit && (
        <Account
          user={user}
          isMe={mine}
          requestTimeoutMs={requestTimeoutMs}
          onChanged={() => {
            setHistoryVersion((v) => v + 1);
            onAccountChanged();
          }}
        />
      )}
      <History
        key={`${user.username}-${String(historyVersion)}-${String(user.version)}-${String(user.active)}`}
        catalog={catalog}
        username={user.username}
        requestTimeoutMs={requestTimeoutMs}
      />
    </Dialog>
  );
}

type AccountProps = {
  user: UserAccount;
  isMe: boolean; // the signed-in user: no deactivating yourself
  requestTimeoutMs: number;
  onChanged: () => void; // the account changed: read it and its history again
};

// Account is the account's actions: reset the password, deactivate or reactivate.
function Account({ user, isMe, requestTimeoutMs, onChanged }: AccountProps) {
  const selfId = useId();
  const [resetting, setResetting] = useState(false);
  const [asking, setAsking] = useState(false);
  const [said, setSaid] = useState<string>();
  const [problem, setProblem] = useState<string>();

  async function changeActive(active: boolean) {
    setAsking(false);
    try {
      await setActive(user.username, active, requestTimeoutMs);
      setProblem(undefined);
      onChanged();
    } catch (e) {
      setProblem(usersMessage(asError(e), "manage"));
    }
  }

  return (
    <section aria-label={ADMIN_TEXT.account} className={styles.account}>
      {resetting ? (
        <ResetPassword
          username={user.username}
          requestTimeoutMs={requestTimeoutMs}
          onDone={(done) => {
            setResetting(false);
            setSaid(done ? ADMIN_TEXT.passwordReset : undefined);
            if (done) {
              onChanged();
            }
          }}
        />
      ) : (
        <div className={styles.actions}>
          <button
            type="button"
            className={styles.secondary}
            onClick={() => {
              setSaid(undefined);
              setResetting(true);
            }}
          >
            {ADMIN_TEXT.resetPassword}
          </button>
          {user.active ? (
            <button
              type="button"
              className={styles.secondary}
              disabled={isMe}
              aria-describedby={isMe ? selfId : undefined}
              onClick={() => {
                setAsking(true);
              }}
            >
              {ADMIN_TEXT.deactivate}
            </button>
          ) : (
            <button
              type="button"
              className={styles.secondary}
              onClick={() => void changeActive(true)}
            >
              {ADMIN_TEXT.reactivate}
            </button>
          )}
        </div>
      )}
      {isMe && (
        <p id={selfId} className={styles.note}>
          {ADMIN_TEXT.cantDeactivateSelf}
        </p>
      )}
      {said && (
        <p role="status" className={styles.note}>
          {said}
        </p>
      )}
      {problem && (
        <p role="alert" className={styles.problem}>
          {problem}
        </p>
      )}
      {asking && (
        <Confirm
          title={`${ADMIN_TEXT.deactivate} ${user.username}?`}
          confirm={ADMIN_TEXT.deactivate}
          cancel={ADMIN_TEXT.cancel}
          onConfirm={() => void changeActive(false)}
          onCancel={() => {
            setAsking(false);
          }}
        >
          <p>{ADMIN_TEXT.deactivateMeans}</p>
        </Confirm>
      )}
    </section>
  );
}

type ResetProps = {
  username: string;
  requestTimeoutMs: number;
  onDone: (reset: boolean) => void;
};

// ResetPassword sets a new password; the user's sessions end.
function ResetPassword({ username, requestTimeoutMs, onDone }: ResetProps) {
  const [password, setPassword] = useState("");
  const [problems, setProblems] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    setBusy(true);
    try {
      await resetPassword(username, password, requestTimeoutMs);
      onDone(true);
    } catch (e) {
      setProblems(passwordProblems(asError(e)));
      setBusy(false);
    }
  }

  return (
    <form className={styles.reset} onSubmit={(e) => void submit(e)} noValidate>
      <PasswordField
        label={ADMIN_TEXT.newPassword}
        value={password}
        problems={problems}
        onChange={setPassword}
      />
      <p className={styles.note}>{`${username} ${ADMIN_TEXT.signedOutSoon}`}</p>
      <div className={styles.actions}>
        <button
          type="button"
          className={styles.secondary}
          onClick={() => {
            onDone(false);
          }}
        >
          {ADMIN_TEXT.cancel}
        </button>
        <button type="submit" className={styles.primary} disabled={busy}>
          {ADMIN_TEXT.resetPassword}
        </button>
      </div>
    </form>
  );
}

// passwordProblems are why a password was refused, in words.
function passwordProblems(error: Error): string[] {
  const codes = error instanceof BackendErrorAnswer ? error.codes : [];
  return hasCodes(codes) ? codes.map(accountFieldMessage) : [usersMessage(error, "manage")];
}

function hasCodes(codes: readonly string[]): boolean {
  return codes.length > 0;
}
