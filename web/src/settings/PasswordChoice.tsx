import { useId } from "react";
import { t } from "../i18n";
import { NewPassword, nothingChosen, type Chosen } from "../NewPassword";
import { warningBox } from "../ui/classes";
import { Check } from "../ui/Field";

type Props = {
  legend: string;
  /** The password, or undefined for an invitation. */
  chosen: Chosen | undefined;
  onChange: (chosen: Chosen | undefined) => void;
  /** Why there can be no invitation. */
  problem?: string;
  /** Who gets it. */
  user: string;
};

/** How someone gets a password: with an invitation, or from the administrator. */
export function PasswordChoice({ legend, chosen, onChange, problem, user }: Props) {
  const name = useId();
  return (
    <div className="space-y-4">
      {problem ? (
        <p className={warningBox}>{problem}</p>
      ) : (
        <fieldset>
          <legend className="text-14 font-medium">{legend}</legend>
          <Check type="radio" name={name} checked={!chosen} onChange={() => onChange(undefined)} note={t.users.byInvitationNote}>
            {t.users.byInvitation}
          </Check>
          <Check type="radio" name={name} checked={!!chosen} onChange={() => onChange(nothingChosen)} note={t.users.byPasswordNote}>
            {t.users.byPassword}
          </Check>
        </fieldset>
      )}
      {chosen && (
        <div className="max-w-80 space-y-4">
          <NewPassword user={user} value={chosen} onChange={onChange} labels={{ first: t.users.theirPassword, again: t.users.theirPasswordAgain }} />
          {problem && <p className="text-13 text-muted">{t.users.byPasswordNote}</p>}
        </div>
      )}
    </div>
  );
}

/** Without an invitation, there has to be a password. */
export const choiceOf = (chosen: Chosen | undefined, problem?: string) => chosen ?? (problem ? nothingChosen : undefined);
/** Whether something was entered. */
export const entered = (chosen: Chosen | undefined) => !!chosen && chosen.password + chosen.again !== "";
