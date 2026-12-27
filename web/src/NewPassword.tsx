import { useEffect, useRef, type ReactNode } from "react";
import { t } from "./i18n";
import { Field, Input } from "./ui/Field";

/** As in internal/auth/auth.go, which has the last word. */
const least = 12;

/** A password as it was entered, twice. */
export type Chosen = { password: string; again: string };
export const nothingChosen: Chosen = { password: "", again: "" };

type Props = {
  value: Chosen;
  onChange: (value: Chosen) => void;
  /** Whose password it is, for the browser that offers to store it. Without it, the form has a field for the name. */
  user?: string;
  /** Of the first field, and of the one below it. */
  labels: { first: string; again: string };
  note?: ReactNode;
  autoFocus?: boolean;
};

/** Two fields for a new password. The browser does not send the form while they are not the same. */
export function NewPassword({ value: { password, again }, onChange, user, labels, note, autoFocus }: Props) {
  const second = useRef<HTMLInputElement>(null);
  useEffect(() => {
    second.current?.setCustomValidity(password === again ? "" : t.newPassword.different);
  }, [password, again]);
  return (
    <>
      {/* Without it, browsers store the password under no name, or a wrong one. */}
      {user !== undefined && <input type="text" name="username" autoComplete="username" value={user} readOnly hidden />}
      <Field label={labels.first} note={note ?? t.newPassword.note({ n: String(least) })}>
        <Input type="password" name="new-password" autoComplete="new-password" required minLength={least} autoFocus={autoFocus} value={password} onChange={(e) => onChange({ password: e.target.value, again })} />
      </Field>
      <Field label={labels.again}>
        <Input ref={second} type="password" name="new-password-again" autoComplete="new-password" required value={again} onChange={(e) => onChange({ password, again: e.target.value })} />
      </Field>
    </>
  );
}
