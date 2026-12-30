import { useState, type FormEvent } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { buttonOf, pictureOf } from "../accounts.ts";
import { api, ApiError, type Account, type ConnectionResult, type DAVSettings, type MailSettings, type Provider, type Security, type ServerText } from "../api";
import ColorPicker from "../ColorPicker";
import SymbolPicker from "../SymbolPicker";
import { say, t } from "../i18n";
import { isOutlookAddress, microsoft, oauthProvider, presets } from "../presets";
import { accountsQuery, providersQuery, reloadAccounts, statusQuery } from "../queries";
import { useSignIn } from "../signIn";
import { Button } from "../ui/Button";
import { errorBox, errorText, warningBox } from "../ui/classes";
import { Check, Field, Input, Select } from "../ui/Field";
import { useAskFirst } from "../unsaved";
import { davLoginMoves, davOf, hasOf, mailLoginMoves, mailOf, same, type Has, type Settings } from "./accountSettings.ts";
import { AccountTrouble } from "./AccountTrouble";
import DavFields from "./DavFields";
import ServerFields from "./ServerFields";
import { Content } from "./Section";

const noMail = { email: "", username: "", saveDrafts: true };
const noDav: DAVSettings = { builtin: false, address: "", mailLogin: true, username: "" };

/** Adds an account, or edits the given one. */
export default function AccountForm({
  account,
  nextColor,
  onDone,
}: {
  account?: Account;
  nextColor: string;
  /** Leads back to the list, and asks first if something would be lost. */
  onDone: () => void;
}) {
  const builtinServer = useQuery(statusQuery).data?.calendarServer;
  const hasBuiltin = useQuery(accountsQuery).data?.some((a) => a.dav?.builtin);
  /** Everyone has the built-in server once, in an account of its own. */
  const builtin = account?.dav?.builtin ? account.dav.address : (builtinServer && !hasBuiltin && builtinServer) || undefined;

  // Each part keeps what was entered while the other one is chosen.
  const [had] = useState<Has>(account ? hasOf(account) : "mail");
  const [has, setHas] = useState(had);
  const [preset, setPreset] = useState(0);
  // Choosing a provider is no input that could be lost.
  const [before] = useState({ name: account?.name ?? "", color: account?.color ?? nextColor, icon: account?.icon ?? "", readOnly: account?.readOnly ?? false });
  const [common, setCommon] = useState(before);
  /** See SymbolPicker. */
  const [newPicture, setNewPicture] = useState<string>();
  const mailBefore = (index: number): MailSettings => (account && mailOf(account)) ?? { ...noMail, ...presets[index].servers };
  const davBefore = (index: number): DAVSettings => (account && davOf(account)) ?? { ...noDav, ...presets[index].dav };
  const [mail, setMail] = useState(() => mailBefore(0));
  const [dav, setDav] = useState(() => davBefore(0));
  const [password, setPassword] = useState("");
  const [davPassword, setDavPassword] = useState("");
  /** Only whoever has chosen it goes to the built-in server, once nothing else is there. */
  const [server, setServer] = useState<"builtin" | "other">();
  const onBuiltin = has === "dav" && (account ? dav.builtin : builtin !== undefined && server !== "other");
  const withMail = has !== "dav";
  const settings: Settings = {
    ...common,
    mail: withMail ? mail : null,
    dav: has === "mail" ? null : { ...dav, builtin: onBuiltin, mailLogin: withMail && dav.mailLogin, ...(onBuiltin && { address: "", contactsAddress: undefined, alsoTo: undefined }) },
  };

  // Prefer signing in over an app password where Scrinium is set up for it.
  const [usePassword, setUsePassword] = useState(account?.mail?.authMethod === "password");
  const providers = useQuery(providersQuery);
  // Those with which someone can sign in only have mail.
  const provider = has === "mail" ? providers.data?.find((p) => p.id === (account?.mail?.provider ?? oauthProvider(mail.imapHost))) : undefined;
  const signIn = useSignIn();
  /** An account that has no password and fixed servers. */
  const signedIn = account?.mail?.authMethod === "xoauth2";
  const withoutPassword = !usePassword && (signedIn || !!provider);
  const oauthOnly = !!presets.find((p) => p.oauth === provider?.id)?.oauthOnly;
  const unsaved = newPicture !== undefined || password !== "" || davPassword !== "" || has !== had || !same(common, before) || !same(mail, mailBefore(preset)) || !same(dav, davBefore(preset));

  const [ownRuleServer] = useState(!!(mail.sieveHost || mail.sievePort || mail.sieveSecurity));
  const mailMoves = !!account && mailLoginMoves(settings, account);
  const passwordNeeded = !account?.mail?.hasPassword || mailMoves;
  const davMoves = !!account && davLoginMoves(settings, account);
  const davPasswordNeeded = !account?.dav?.hasPassword || davMoves;
  const newWithoutPassword = !account && withMail && withoutPassword;
  const unencrypted =
    (withMail && !withoutPassword && (mail.imapSecurity === "none" || (!common.readOnly && (mail.smtpSecurity === "none" || mail.sieveSecurity === "none")))) ||
    (!!settings.dav && !onBuiltin && [dav.address, dav.contactsAddress].some((a) => /^\s*http:/i.test(a ?? "")));

  const passwords = { password: (withMail && password) || undefined, davPassword: (settings.dav && !settings.dav.mailLogin && davPassword) || undefined };
  const test = useMutation({
    mutationFn: () => api.testAccount({ enabled: account?.enabled ?? true, ...settings, ...passwords, accountId: account?.id }),
  });
  const save = useMutation({
    mutationFn: (now: Settings) => (account ? api.updateAccount(account.id, { ...now, ...passwords, newPicture }) : api.createAccount({ enabled: true, ...now, ...passwords, newPicture })),
    onSuccess: async () => {
      await reloadAccounts();
      saved();
      onDone();
    },
  });
  const saved = useAskFirst(unsaved, t.account.discardText);

  // Results only say something about the input they were made with.
  function resetResults() {
    test.reset();
    save.reset();
    signIn.reset();
  }

  function change(patch: Partial<typeof common>) {
    setCommon((old) => ({ ...old, ...patch }));
    resetResults();
  }

  function changeMail(patch: Partial<MailSettings>) {
    setMail((old) => ({ ...old, ...patch }));
    resetResults();
  }

  function changeDav({ builtin: chosen, ...patch }: Partial<DAVSettings>) {
    if (chosen !== undefined) {
      setServer(chosen ? "builtin" : "other");
    }
    setDav((old) => ({ ...old, ...patch }));
    resetResults();
  }

  function choosePreset(index: number) {
    setPreset(index);
    setUsePassword(false);
    changeMail(presets[index].servers);
    changeDav({ address: "", contactsAddress: undefined, alsoTo: undefined, ...presets[index].dav });
  }

  function changeHas(next: Has) {
    setHas(next);
    if (!account && next === "both" && presets[preset].oauth) {
      choosePreset(0);
    }
    resetResults();
  }

  /** Without fields for the outgoing server, it stays as it was. */
  function changeReadOnly(readOnly: boolean) {
    if (readOnly) {
      const { smtpHost, smtpPort, smtpSecurity } = mailBefore(preset);
      changeMail({ smtpHost, smtpPort, smtpSecurity });
    }
    change({ readOnly });
  }

  function changeEmail(email: string) {
    // Most providers use the address as user name; follow it until edited.
    changeMail(mail.username === mail.email ? { email, username: email } : { email });
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    resetResults();
    if (newWithoutPassword && provider) {
      const { name, color, icon, readOnly } = common;
      // The provider's page takes the place of this one, and the account is there afterwards.
      signIn.mutate({ provider, body: { email: mail.email, name, color, icon, readOnly, newPicture }, email: mail.email, onLeave: saved, onSignedIn: onDone });
    } else {
      save.mutate(settings);
    }
  }

  const hint = !account && withMail && !withoutPassword ? presets[preset].hint : undefined;
  const busy = test.isPending || save.isPending || signIn.isPending;
  const error = signIn.error ?? save.error ?? test.error;
  /** A server that keeps the data on another one, which the user can allow. */
  const other = otherServer(save.error) ?? otherServer(test.data?.dav?.error);
  const allow = (host: string) => {
    const next = { ...dav, alsoTo: [...(dav.alsoTo ?? []), `https://${host}`] };
    setDav(next);
    resetResults();
    save.mutate({ ...settings, dav: { ...settings.dav!, alsoTo: next.alsoTo } });
  };

  return (
    <form
      onSubmit={submit}
      onKeyDown={(e) => {
        if (e.key === "Escape" && !e.defaultPrevented) {
          e.preventDefault();
          onDone();
        }
      }}
      className="flex min-h-0 flex-1 flex-col"
    >
      <Content>
        <div className="space-y-6">
          {account && <AccountTrouble account={account} inForm />}
          {!signedIn && !account?.dav?.builtin && (
            <Field label={t.account.has}>
              <Select value={has} onChange={(e) => changeHas(e.target.value as Has)}>
                <option value="mail">{t.account.hasMail}</option>
                <option value="dav">{t.account.hasDav}</option>
                <option value="both">{t.account.hasBoth}</option>
              </Select>
            </Field>
          )}
          {account?.mail && !withMail && <p className={warningBox}>{t.account.removesMail}</p>}
          {account?.dav && has === "mail" && <p className={warningBox}>{t.account.removesDav}</p>}
          {!account && withMail && (
            <Field label={t.account.provider}>
              <Select value={preset} onChange={(e) => choosePreset(Number(e.target.value))}>
                {presets.map(
                  (p, i) =>
                    (has === "mail" || !p.oauth) && (
                      <option key={i} value={i}>
                        {p.name || t.account.otherProvider}
                      </option>
                    ),
                )}
              </Select>
            </Field>
          )}
          {hint && <p className={warningBox}>{t.account.hints[hint]}</p>}
          {!account && withMail && preset !== microsoft && isOutlookAddress(mail.email) && <p className={warningBox}>{t.account.chooseMicrosoft({ name: presets[microsoft].name })}</p>}

          <div className="grid gap-4 @lg:grid-cols-2">
            {withMail && (
              <Field label={t.account.email}>
                <Input type="email" required autoFocus={!account} disabled={signedIn && withoutPassword} autoComplete="off" value={mail.email} onChange={(e) => changeEmail(e.target.value)} />
              </Field>
            )}
            <Field label={t.account.name}>
              <Input maxLength={100} placeholder={(withMail && mail.email) || t.account.nameExamples} value={common.name} onChange={(e) => change({ name: e.target.value })} />
            </Field>
            {withMail && !withoutPassword && (
              <>
                <Field label={t.userName}>
                  <Input required autoComplete="off" autoCapitalize="none" value={mail.username} onChange={(e) => changeMail({ username: e.target.value })} />
                </Field>
                <Field label={t.password} note={account?.mail?.hasPassword && mailMoves && t.account.passwordAgain}>
                  <Input
                    type="password"
                    required={passwordNeeded}
                    autoComplete="new-password"
                    placeholder={passwordNeeded ? "" : t.account.unchanged}
                    value={password}
                    onChange={(e) => {
                      setPassword(e.target.value);
                      resetResults();
                    }}
                  />
                </Field>
              </>
            )}
          </div>
          {provider && (account || !oauthOnly) && (
            <SignInChoice
              account={account}
              provider={provider}
              withoutPassword={withoutPassword}
              passwordPossible={!oauthOnly}
              unsaved={!!account && unsaved}
              busy={busy}
              onSignIn={(accountId) => signIn.mutate({ provider, body: { accountId }, email: mail.email, onLeave: saved, onSignedIn: onDone })}
              onSwitch={() => {
                setUsePassword(withoutPassword);
                setPassword("");
                resetResults();
              }}
            />
          )}

          {settings.dav && (
            <DavFields
              dav={{ ...settings.dav, ...(!onBuiltin && { address: dav.address }) }}
              builtin={has === "dav" ? builtin : undefined}
              fixed={!!account}
              mail={withMail ? mail.email : undefined}
              password={davPassword}
              passwordNeeded={davPasswordNeeded}
              passwordAgain={!!account?.dav?.hasPassword && davMoves}
              onChange={changeDav}
              onPassword={(next) => {
                setDavPassword(next);
                resetResults();
              }}
            />
          )}

          <ColorPicker value={common.color} onChange={(color) => change({ color })} />
          <SymbolPicker
            value={common.icon}
            onChange={(icon) => change({ icon })}
            stored={pictureOf(account?.id, account?.picture)}
            picture={newPicture}
            onPicture={setNewPicture}
            initials={buttonOf({ ...common, name: common.name || mail.email }).initials}
            color={common.color}
          />

          <Check checked={common.readOnly} note={t.account.readOnlyNote} onChange={(e) => changeReadOnly(e.target.checked)}>
            {t.account.readOnly}
          </Check>

          {withMail && !withoutPassword && (
            <>
              <ServerFields
                title={t.account.incoming}
                host={mail.imapHost}
                port={mail.imapPort}
                security={mail.imapSecurity}
                ports={{ tls: 993, starttls: 143, none: 143 }}
                onChange={(s) => changeMail({ imapHost: s.host, imapPort: s.port, imapSecurity: s.security as Security })}
              />
              {!common.readOnly && (
                <ServerFields
                  title={t.account.outgoing}
                  host={mail.smtpHost}
                  port={mail.smtpPort}
                  security={mail.smtpSecurity}
                  ports={{ tls: 465, starttls: 587, none: 25 }}
                  onChange={(s) => changeMail({ smtpHost: s.host, smtpPort: s.port, smtpSecurity: s.security as Security })}
                />
              )}
              {account && !common.readOnly && (
                <details open={ownRuleServer}>
                  <summary className="min-h-11 cursor-pointer py-2.5 text-15 font-semibold">{t.account.ruleServer}</summary>
                  <p className="mb-3 text-13 text-muted">{t.account.ruleServerNote}</p>
                  <ServerFields
                    title={t.account.ruleServer}
                    hideTitle
                    usual={{ host: mail.imapHost, port: 4190 }}
                    host={mail.sieveHost ?? ""}
                    port={mail.sievePort ?? 0}
                    security={mail.sieveSecurity ?? ""}
                    // The server knows an empty one, and the type does not say so.
                    onChange={(s) => changeMail({ sieveHost: s.host, sievePort: s.port, sieveSecurity: s.security as Security })}
                  />
                </details>
              )}
            </>
          )}
          {unencrypted && <p className={warningBox}>{t.account.unencrypted}</p>}

          {withMail && !newWithoutPassword && !common.readOnly && (
            <div>
              {!withoutPassword && (
                <Check checked={mail.saveSent} onChange={(e) => changeMail({ saveSent: e.target.checked })}>
                  {t.account.saveSent}
                </Check>
              )}
              <Check checked={mail.saveDrafts} note={t.account.saveDraftsNote} onChange={(e) => changeMail({ saveDrafts: e.target.checked })}>
                {t.account.saveDrafts}
              </Check>
            </div>
          )}
        </div>
      </Content>
      <div data-buttons className="shrink-0 space-y-3 border-t border-line px-5 py-3 md:px-6 wide:px-10">
        {test.data && (
          <ul role="status" className="max-w-180 space-y-1">
            {test.data.imap && <Result name="IMAP" result={test.data.imap} />}
            {test.data.smtp && <Result name="SMTP" result={test.data.smtp} />}
            {test.data.dav && <Result name="CalDAV/CardDAV" result={test.data.dav} />}
          </ul>
        )}
        {error && (
          <p role="alert" className={`max-w-180 ${errorBox}`}>
            {error.message}
          </p>
        )}
        <div className="@container flex max-w-180 flex-wrap justify-end gap-2">
          {!newWithoutPassword && (
            <Button
              disabled={busy}
              onClick={(e) => {
                if (e.currentTarget.form!.reportValidity()) {
                  resetResults();
                  test.mutate();
                }
              }}
              className="mr-auto"
            >
              {test.isPending ? t.account.testing : t.account.test}
            </Button>
          )}
          {other && (
            <Button disabled={busy} onClick={() => allow(other)}>
              {t.account.allow({ host: other })}
            </Button>
          )}
          {/* Without room for three, the arrow on top is enough. */}
          <Button onClick={onDone} className={newWithoutPassword ? "" : "@max-md:hidden"}>
            {t.cancel}
          </Button>
          <Button kind="main" type="submit" disabled={busy}>
            {newWithoutPassword ? t.account.signInWith({ provider: provider?.name ?? "" }) : save.isPending ? t.saving : t.save}
          </Button>
        </div>
      </div>
    </form>
  );
}

/** The host that an error is about, if the login could go there, too. */
function otherServer(error: Error | ServerText | null | undefined): string | undefined {
  const { code, values } = error instanceof ApiError ? error : Array.isArray(error) ? (error[0] ?? {}) : {};
  return code === "calendarOtherServer" ? values?.host : undefined;
}

type SignInChoiceProps = {
  account?: Account;
  provider: Provider;
  withoutPassword: boolean;
  /** The provider accepts passwords, too. */
  passwordPossible: boolean;
  unsaved: boolean;
  busy: boolean;
  onSignIn: (accountId: number) => void;
  onSwitch: () => void;
};

/** Signs in to an existing account, or switches between that and a password. */
function SignInChoice(props: SignInChoiceProps) {
  const { account, provider, withoutPassword, unsaved } = props;
  const signedIn = account?.mail?.authMethod === "xoauth2";
  return (
    <div className="flex flex-wrap items-center gap-3">
      {account && (!signedIn || withoutPassword) && (
        <Button disabled={props.busy || unsaved} onClick={() => props.onSignIn(account.id)}>
          {signedIn ? t.settings.signInAgain : t.account.signInWith({ provider: provider.name })}
        </Button>
      )}
      {account && unsaved && !signedIn && (
        <span className="text-muted">{t.account.saveFirst}</span>
      )}
      {(!account || signedIn) && props.passwordPossible && (
        <button type="button" onClick={props.onSwitch} className="min-h-11 text-accent underline max-md:min-h-12">
          {withoutPassword ? t.account.passwordInstead : t.account.signInInstead({ provider: provider.name })}
        </button>
      )}
    </div>
  );
}

function Result({ name, result }: { name: string; result: ConnectionResult }) {
  return (
    <li className={result.ok ? "text-success" : errorText}>
      {result.ok ? `✓ ${t.account.loginWorks({ protocol: name })}` : `✗ ${name}: ${say(result.error)}`}
    </li>
  );
}
