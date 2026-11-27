import { useId, useState } from "react";
import { ADMIN_TEXT } from "@/features/admin-panel/constants";
import { hasAny } from "@/features/admin-panel/describe";
import styles from "@/features/admin-panel/PasswordField/PasswordField.module.css";

type Props = {
  label: string; // "Password", "New password"
  value: string;
  problems: readonly string[]; // why the server refused it, in words
  onChange: (value: string) => void;
};

// PasswordField is a password with its rules said up front, a Show password
// switch (there's no second field to catch a typo), and the server's
// reasons under it when it was refused.
export function PasswordField({ label, value, problems, onChange }: Props) {
  const id = useId();
  const [shown, setShown] = useState(false);
  const refused = hasAny(problems);
  return (
    <div className={styles.field}>
      <label htmlFor={`${id}-input`} className={styles.label}>
        {label}
      </label>
      <input
        id={`${id}-input`}
        type={shown ? "text" : "password"}
        autoComplete="new-password"
        value={value}
        aria-invalid={refused || undefined}
        aria-describedby={
          refused ? problems.map((_, i) => problemId(id, i)).join(" ") : `${id}-rules`
        }
        onChange={(e) => {
          onChange(e.target.value);
        }}
      />
      <label className={styles.show}>
        <input
          type="checkbox"
          checked={shown}
          onChange={() => {
            setShown((s) => !s);
          }}
        />
        {ADMIN_TEXT.showPassword}
      </label>
      <p id={`${id}-rules`} className={styles.rules}>
        {ADMIN_TEXT.passwordRules}
      </p>
      {refused && (
        <p className={styles.problem}>
          {problems.map((problem, i) => (
            <span key={problem} id={problemId(id, i)}>
              {problem}
            </span>
          ))}
        </p>
      )}
    </div>
  );
}

// problemId names the i-th reason, so the field is described by each in turn.
function problemId(id: string, i: number): string {
  return `${id}-problem-${String(i)}`;
}
