import { useState, type FormEvent } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api, type Account, type AccountSettings, type ConnectionResult, type Provider, type Security } from "../api";
import ColorPicker from "../ColorPicker";
import { say, t } from "../i18n";
import { isOutlookAddress, microsoft, oauthProvider, presets } from "../presets";
import { providersQuery, reloadAccounts } from "../queries";
import { useSignIn } from "../signIn";
import { Button } from "../ui/Button";
import { errorBox, errorText, warningBox } from "../ui/classes";
import { Check, Field, Input, Select } from "../ui/Field";
import { useAskFirst } from "../unsaved";
import { AccountTrouble } from "./AccountTrouble";
import ServerFields from "./ServerFields";
import { Content } from "./Section";

const connectionFields = [
  "imapHost",
  "imapPort",
  "imapSecurity",
  "smtpHost",
  "smtpPort",
  "smtpSecurity",
  "username",
  "sieveHost",
  "sievePort",
  "sieveSecurity",
] as const;

/** Pausing is a button in the list, and the form leaves it as it is. */
type Settings = Omit<AccountSettings, "enabled">;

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
  const [preset, setPreset] = useState(0);
  // Choosing a provider is no input that could be lost.
  const [fresh] = useState({ displayName: "", email: "", color: nextColor, username: "", saveDrafts: true, readOnly: false });
  const [settings, setSettings] = useState<Settings>(() => (account ? pickSettings(account) : { ...fresh, ...presets[0].servers }));
  const [password, setPassword] = useState("");
  // Prefer signing in over an app password where Scrinium is set up for it.
  const [usePassword, setUsePassword] = useState(account?.authMethod === "password");
  const providers = useQuery(providersQuery);
  const provider = providers.data?.find((p) => p.id === (account?.provider ?? oauthProvider(settings.imapHost)));
  const signIn = useSignIn();
  /** An account that has no password and fixed servers. */
  const signedIn = account?.authMethod === "xoauth2";
  const withoutPassword = !usePassword && (signedIn || !!provider);
  const oauthOnly = !!presets.find((p) => p.oauth === provider?.id)?.oauthOnly;
  const unsaved = password !== "" || !sameSettings(settings, account ?? { ...fresh, ...presets[preset].servers });

  const [ownRuleServer] = useState(!!(account?.sieveHost || account?.sievePort || account?.sieveSecurity));
  const connectionChanged = !!account && connectionFields.some((key) => differ(settings[key], account[key]));
  const passwordNeeded = !account?.hasPassword || connectionChanged;
  const newWithoutPassword = !account && withoutPassword;
  const unencrypted = settings.imapSecurity === "none" || (!settings.readOnly && (settings.smtpSecurity === "none" || settings.sieveSecurity === "none"));

  const test = useMutation({
    mutationFn: () => api.testAccount({ enabled: account?.enabled ?? true, ...settings, password: password || undefined, accountId: account?.id }),
  });
  const save = useMutation({
    mutationFn: () =>
      account ? api.updateAccount(account.id, { ...settings, password: password || undefined }) : api.createAccount({ enabled: true, ...settings, password }),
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

  function change(patch: Partial<Settings>) {
    setSettings((old) => ({ ...old, ...patch }));
    resetResults();
  }

  /** Without fields for the outgoing server, it stays as it was. */
  function changeReadOnly(readOnly: boolean) {
    const { smtpHost, smtpPort, smtpSecurity } = account ?? presets[preset].servers;
    change({ readOnly, ...(readOnly && { smtpHost, smtpPort, smtpSecurity }) });
  }

  function changeEmail(email: string) {
    // Most providers use the address as user name; follow it until edited.
    change(settings.username === settings.email ? { email, username: email } : { email });
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    resetResults();
    if (newWithoutPassword && provider) {
      const { email, displayName, color, readOnly } = settings;
      // The provider's page takes the place of this one, and the account is there afterwards.
      signIn.mutate({ provider: provider.id, body: { email, displayName, color, readOnly }, onLeave: saved });
    } else {
      save.mutate();
    }
  }

  const hint = !account && !withoutPassword ? presets[preset].hint : undefined;
  const busy = test.isPending || save.isPending || signIn.isPending;
  const error = signIn.error ?? save.error ?? test.error;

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
          {!account && (
            <Field label={t.account.provider}>
              <Select
                value={preset}
                onChange={(e) => {
                  const index = Number(e.target.value);
                  setPreset(index);
                  setUsePassword(false);
                  change(presets[index].servers);
                }}
              >
                {presets.map((p, i) => (
                  <option key={i} value={i}>
                    {p.name || t.account.otherProvider}
                  </option>
                ))}
              </Select>
            </Field>
          )}
          {hint && <p className={warningBox}>{t.account.hints[hint]}</p>}
          {!account && preset !== microsoft && isOutlookAddress(settings.email) && (
            <p className={warningBox}>{t.account.chooseMicrosoft({ name: presets[microsoft].name })}</p>
          )}

          <div className="grid gap-4 @lg:grid-cols-2">
            <Field label={t.account.email}>
              <Input type="email" required disabled={signedIn && withoutPassword} autoFocus={!account} autoComplete="off" value={settings.email} onChange={(e) => changeEmail(e.target.value)} />
            </Field>
            <Field label={t.account.name}>
              <Input maxLength={100} placeholder={settings.email || t.account.nameExamples} value={settings.displayName} onChange={(e) => change({ displayName: e.target.value })} />
            </Field>
            {!withoutPassword && (
              <>
                <Field label={t.userName}>
                  <Input required autoComplete="off" autoCapitalize="none" value={settings.username} onChange={(e) => change({ username: e.target.value })} />
                </Field>
                <Field label={t.password} note={account?.hasPassword && connectionChanged && t.account.passwordAgain}>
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
              onSignIn={(accountId) => signIn.mutate({ provider: provider.id, body: { accountId } })}
              onSwitch={() => {
                setUsePassword(withoutPassword);
                setPassword("");
                resetResults();
              }}
            />
          )}

          <ColorPicker value={settings.color} onChange={(color) => change({ color })} />

          <Check checked={settings.readOnly} note={t.account.readOnlyNote} onChange={(e) => changeReadOnly(e.target.checked)}>
            {t.account.readOnly}
          </Check>

          {!withoutPassword && (
            <>
              <ServerFields
                title={t.account.incoming}
                host={settings.imapHost}
                port={settings.imapPort}
                security={settings.imapSecurity}
                ports={{ tls: 993, starttls: 143, none: 143 }}
                onChange={(s) => change({ imapHost: s.host, imapPort: s.port, imapSecurity: s.security as Security })}
              />
              {!settings.readOnly && (
                <ServerFields
                  title={t.account.outgoing}
                  host={settings.smtpHost}
                  port={settings.smtpPort}
                  security={settings.smtpSecurity}
                  ports={{ tls: 465, starttls: 587, none: 25 }}
                  onChange={(s) => change({ smtpHost: s.host, smtpPort: s.port, smtpSecurity: s.security as Security })}
                />
              )}
              {account && !settings.readOnly && (
                <details open={ownRuleServer}>
                  <summary className="min-h-11 cursor-pointer py-2.5 text-15 font-semibold">{t.account.ruleServer}</summary>
                  <p className="mb-3 text-13 text-muted">{t.account.ruleServerNote}</p>
                  <ServerFields
                    title={t.account.ruleServer}
                    hideTitle
                    usual={{ host: settings.imapHost, port: 4190 }}
                    host={settings.sieveHost ?? ""}
                    port={settings.sievePort ?? 0}
                    security={settings.sieveSecurity ?? ""}
                    // The server knows an empty one, and the type does not say so.
                    onChange={(s) => change({ sieveHost: s.host, sievePort: s.port, sieveSecurity: s.security as Security })}
                  />
                </details>
              )}
              {unencrypted && <p className={warningBox}>{t.account.unencrypted}</p>}
            </>
          )}

          {!newWithoutPassword && !settings.readOnly && (
            <div>
              {!withoutPassword && (
                <Check checked={settings.saveSent} onChange={(e) => change({ saveSent: e.target.checked })}>
                  {t.account.saveSent}
                </Check>
              )}
              <Check checked={settings.saveDrafts} note={t.account.saveDraftsNote} onChange={(e) => change({ saveDrafts: e.target.checked })}>
                {t.account.saveDrafts}
              </Check>
            </div>
          )}
        </div>
      </Content>
      <div data-buttons className="shrink-0 space-y-3 border-t border-line px-5 py-3 md:px-6 wide:px-10">
        {test.data && (
          <ul role="status" className="max-w-180 space-y-1">
            <Result name="IMAP" result={test.data.imap} />
            {test.data.smtp && <Result name="SMTP" result={test.data.smtp} />}
          </ul>
        )}
        {error && (
          <p role="alert" className={`max-w-180 ${errorBox}`}>
            {error.message}
          </p>
        )}
        <div className="@container flex max-w-180 justify-end gap-2">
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
  const signedIn = account?.authMethod === "xoauth2";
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

function pickSettings(a: Account): Settings {
  const {
    id: _id,
    enabled: _enabled,
    hasPassword: _hasPassword,
    authMethod: _authMethod,
    provider: _provider,
    needsSignIn: _needsSignIn,
    senders: _senders,
    authServer: _authServer,
    hasRules: _hasRules,
    autoReply: _autoReply,
    ...settings
  } = a;
  return settings;
}

function sameSettings(settings: Settings, before: Settings): boolean {
  return (Object.keys(settings) as (keyof Settings)[]).every((key) => !differ(settings[key], before[key]));
}

/** The server leaves out what is as usual. */
const differ = <T,>(a: T, b: T) => (a || undefined) !== (b || undefined);

function Result({ name, result }: { name: string; result: ConnectionResult }) {
  return (
    <li className={result.ok ? "text-success" : errorText}>
      {result.ok ? `✓ ${t.account.loginWorks({ protocol: name })}` : `✗ ${name}: ${say(result.error)}`}
    </li>
  );
}
