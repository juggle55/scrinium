import { useMutation } from "@tanstack/react-query";
import { api, type DAVSettings } from "../api";
import { t } from "../i18n";
import { Button } from "../ui/Button";
import { errorText } from "../ui/classes";
import { Check, Field, Input, Select } from "../ui/Field";

type Props = {
  dav: DAVSettings;
  /** The address of the built-in server, if this account could be the one for it, or is it. */
  builtin?: string;
  /** An account cannot move there or away. */
  fixed: boolean;
  /** The address of the mail in the same account, whose login can be used, too. */
  mail?: string;
  password: string;
  passwordNeeded: boolean;
  /** The stored one cannot go where it would go now. */
  passwordAgain: boolean;
  onChange: (patch: Partial<DAVSettings>) => void;
  onPassword: (password: string) => void;
};

/** Where the calendars and contacts of an account are, and how to log in there. */
export default function DavFields({ dav, builtin, fixed, mail, password, passwordNeeded, passwordAgain, onChange, onPassword }: Props) {
  const find = useMutation({
    mutationFn: () => api.findCalendarServer({ of: dav.address.trim() || mail || dav.username }),
    onSuccess: ({ address, contactsAddress }) => onChange({ address, contactsAddress, alsoTo: undefined }),
  });
  const change = (patch: Partial<DAVSettings>) => {
    find.reset();
    onChange(patch);
  };
  return (
    <fieldset className="min-w-0 space-y-4">
      <legend className="mb-2 text-15 font-semibold">{t.account.hasDav}</legend>
      {builtin !== undefined && !fixed && (
        <Field label={t.account.which}>
          <Select value={dav.builtin ? "builtin" : "other"} onChange={(e) => change({ builtin: e.target.value === "builtin" })}>
            <option value="builtin">{t.account.builtin}</option>
            <option value="other">{t.account.otherServer}</option>
          </Select>
        </Field>
      )}
      {dav.builtin ? (
        <Field label={t.account.davAddress}>
          <Input disabled value={builtin ?? dav.address} />
        </Field>
      ) : (
        <>
          <div className="flex items-start gap-2">
            <Field label={t.account.davAddress} note={t.account.davAddressNote} className="min-w-0 flex-1">
              <Input required autoComplete="off" autoCapitalize="none" spellCheck={false} placeholder="https://dav.example.org" value={dav.address} onChange={(e) => change({ address: e.target.value, alsoTo: undefined })} />
            </Field>
            <Button disabled={find.isPending || !(dav.address.trim() || mail || dav.username)} onClick={() => find.mutate()} className="mt-6 shrink-0">
              {find.isPending ? t.account.finding : t.account.find}
            </Button>
          </div>
          {find.isError && (
            <p role="alert" className={`text-14 ${errorText}`}>
              {find.error.message}
            </p>
          )}
          <Field label={t.account.contactsAddress} note={t.account.contactsAddressNote}>
            <Input autoComplete="off" autoCapitalize="none" spellCheck={false} value={dav.contactsAddress ?? ""} onChange={(e) => change({ contactsAddress: e.target.value, alsoTo: undefined })} />
          </Field>
          {!!dav.alsoTo?.length && <p className="text-13 text-muted">{t.account.alsoTo({ hosts: dav.alsoTo.map((a) => new URL(a).host).join(", ") })}</p>}
        </>
      )}
      {mail !== undefined && (
        <Check checked={dav.mailLogin} onChange={(e) => change({ mailLogin: e.target.checked })}>
          {t.account.mailLogin}
        </Check>
      )}
      {!dav.mailLogin && (
        <div>
          <div className="grid gap-4 @lg:grid-cols-2">
            {/* Next to those of the mail, they need names of their own. */}
            <Field label={mail === undefined ? t.userName : t.account.davUserName}>
              <Input required autoComplete="off" autoCapitalize="none" spellCheck={false} value={dav.username} onChange={(e) => change({ username: e.target.value })} />
            </Field>
            <Field label={mail === undefined ? t.password : t.account.davPassword} note={passwordAgain && t.account.passwordAgain}>
              <Input type="password" required={passwordNeeded} autoComplete="new-password" placeholder={passwordNeeded ? "" : t.account.unchanged} value={password} onChange={(e) => onPassword(e.target.value)} />
            </Field>
          </div>
          <p className="mt-1.5 text-13 text-muted">{t.account.davNote}</p>
        </div>
      )}
    </fieldset>
  );
}
