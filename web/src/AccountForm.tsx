import { useState, type FormEvent } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api, type Account, type AccountSettings, type ConnectionResult, type Provider } from "./api";
import ColorPicker from "./ColorPicker";
import { say, t } from "./i18n";
import { Labelled } from "./parts";
import { isOutlookAddress, microsoft, oauthProvider, presets } from "./presets";
import { providersQuery, reloadAccounts } from "./queries";
import ServerFields from "./ServerFields";
import { useSignIn } from "./signIn";
import { errorBox, errorText, field, primaryButton, secondaryButton, warningBox } from "./ui";

const connectionFields = [
  "imapHost",
  "imapPort",
  "imapSecurity",
  "smtpHost",
  "smtpPort",
  "smtpSecurity",
  "username",
] as const;

/** Adds an account, or edits the given one. */
export default function AccountForm({
  account,
  nextColor,
  onDone,
}: {
  account?: Account;
  nextColor: string;
  onDone: () => void;
}) {
  const [preset, setPreset] = useState(0);
  const [settings, setSettings] = useState<AccountSettings>(() =>
    account
      ? pickSettings(account)
      : { displayName: "", email: "", color: nextColor, username: "", enabled: true, ...presets[0].servers, saveDrafts: true, readOnly: false },
  );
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
  const unsaved = !!account && (password !== "" || !sameSettings(settings, account));

  const connectionChanged = !!account && connectionFields.some((key) => settings[key] !== account[key]);
  const passwordNeeded = !account?.hasPassword || connectionChanged;
  const newWithoutPassword = !account && withoutPassword;
  const unencrypted = settings.imapSecurity === "none" || (!settings.readOnly && settings.smtpSecurity === "none");

  const test = useMutation({
    mutationFn: () => api.testAccount({ ...settings, password: password || undefined, accountId: account?.id }),
  });
  const save = useMutation({
    mutationFn: () =>
      account ? api.updateAccount(account.id, { ...settings, password: password || undefined }) : api.createAccount({ ...settings, password }),
    onSuccess: async () => {
      await reloadAccounts();
      onDone();
    },
  });

  // Results only say something about the input they were made with.
  function resetResults() {
    test.reset();
    save.reset();
    signIn.reset();
  }

  function change(patch: Partial<AccountSettings>) {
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
    const submitter = (event.nativeEvent as SubmitEvent).submitter as HTMLButtonElement | null;
    resetResults();
    if (newWithoutPassword && provider) {
      const { email, displayName, color, readOnly } = settings;
      signIn.mutate({ provider: provider.id, body: { email, displayName, color, readOnly } });
    } else if (submitter?.value === "test") {
      test.mutate();
    } else {
      save.mutate();
    }
  }

  const hint = !account && !withoutPassword ? presets[preset].hint : undefined;
  const busy = test.isPending || save.isPending || signIn.isPending;
  const error = signIn.error ?? save.error ?? test.error;

  return (
    <form onSubmit={submit} className="space-y-5">
      <h2 className="text-base font-semibold">{account ? t.account.edit({ name: account.displayName }) : t.account.add}</h2>

      {!account && (
        <Labelled label={t.account.provider}>
          <select
            className={field}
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
          </select>
        </Labelled>
      )}
      {hint && <p className={warningBox}>{t.account.hints[hint]}</p>}
      {!account && preset !== microsoft && isOutlookAddress(settings.email) && (
        <p className={warningBox}>{t.account.chooseMicrosoft({ name: presets[microsoft].name })}</p>
      )}

      <div className="grid gap-4 sm:grid-cols-2">
        <Labelled label={t.account.email}>
          <input
            className={field}
            type="email"
            required
            disabled={signedIn && withoutPassword}
            autoFocus={!account}
            autoComplete="off"
            value={settings.email}
            onChange={(e) => changeEmail(e.target.value)}
          />
        </Labelled>
        <Labelled label={t.account.name}>
          <input
            className={field}
            maxLength={100}
            placeholder={settings.email || t.account.nameExamples}
            value={settings.displayName}
            onChange={(e) => change({ displayName: e.target.value })}
          />
        </Labelled>
        {!withoutPassword && (
          <>
            <Labelled label={t.userName}>
              <input
                className={field}
                required
                autoComplete="off"
                autoCapitalize="none"
                value={settings.username}
                onChange={(e) => change({ username: e.target.value })}
              />
            </Labelled>
            <Labelled label={t.password}>
              <input
                className={field}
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
            </Labelled>
          </>
        )}
      </div>
      {provider && (account || !oauthOnly) && (
        <SignInChoice
          account={account}
          provider={provider}
          withoutPassword={withoutPassword}
          passwordPossible={!oauthOnly}
          unsaved={unsaved}
          busy={busy}
          onSignIn={(accountId) => signIn.mutate({ provider: provider.id, body: { accountId } })}
          onSwitch={() => {
            setUsePassword(withoutPassword);
            setPassword("");
            resetResults();
          }}
        />
      )}
      {account?.hasPassword && connectionChanged && (
        <p className="text-sm text-zinc-500">{t.account.passwordAgain}</p>
      )}

      <ColorPicker value={settings.color} onChange={(color) => change({ color })} />

      <div>
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" checked={settings.readOnly} onChange={(e) => changeReadOnly(e.target.checked)} />
          {t.account.readOnly}
        </label>
        <p className="pl-5 text-sm text-zinc-500">{t.account.readOnlyNote}</p>
      </div>

      {!withoutPassword && (
        <>
          <ServerFields
            title={t.account.incoming}
            host={settings.imapHost}
            port={settings.imapPort}
            security={settings.imapSecurity}
            ports={{ tls: 993, starttls: 143, none: 143 }}
            onChange={(s) => change({ imapHost: s.host, imapPort: s.port, imapSecurity: s.security })}
          />
          {!settings.readOnly && (
            <>
              <ServerFields
                title={t.account.outgoing}
                host={settings.smtpHost}
                port={settings.smtpPort}
                security={settings.smtpSecurity}
                ports={{ tls: 465, starttls: 587, none: 25 }}
                onChange={(s) => change({ smtpHost: s.host, smtpPort: s.port, smtpSecurity: s.security })}
              />
              <label className="flex items-center gap-2 text-sm">
                <input
                  type="checkbox"
                  checked={settings.saveSent}
                  onChange={(e) => change({ saveSent: e.target.checked })}
                />
                {t.account.saveSent}
              </label>
            </>
          )}
          {unencrypted && (
            <p className={warningBox}>{t.account.unencrypted}</p>
          )}
        </>
      )}

      {!newWithoutPassword && !settings.readOnly && (
        <div>
          <label className="flex items-center gap-2 text-sm">
            <input type="checkbox" checked={settings.saveDrafts} onChange={(e) => change({ saveDrafts: e.target.checked })} />
            {t.account.saveDrafts}
          </label>
          <p className="pl-5 text-sm text-zinc-500">{t.account.saveDraftsNote}</p>
        </div>
      )}

      {test.data && (
        <ul role="status" className="space-y-1 text-sm">
          <Result name="IMAP" result={test.data.imap} />
          {test.data.smtp && <Result name="SMTP" result={test.data.smtp} />}
        </ul>
      )}
      {error && (
        <p role="alert" className={errorBox}>
          {error.message}
        </p>
      )}

      <div className="flex flex-wrap gap-2">
        {/* First in the form, so Enter saves. */}
        <button type="submit" value="save" disabled={busy} className={primaryButton}>
          {newWithoutPassword ? t.account.signInWith({ provider: provider?.name ?? "" }) : save.isPending ? t.saving : t.save}
        </button>
        {!newWithoutPassword && (
          <button type="submit" value="test" disabled={busy} className={secondaryButton}>
            {test.isPending ? t.account.testing : t.account.test}
          </button>
        )}
        <button type="button" onClick={onDone} className={secondaryButton}>
          {t.cancel}
        </button>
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
    <div className="flex flex-wrap items-center gap-3 text-sm">
      {account && (!signedIn || withoutPassword) && (
        <button
          type="button"
          disabled={props.busy || unsaved}
          onClick={() => props.onSignIn(account.id)}
          className={secondaryButton}
        >
          {signedIn ? t.settings.signInAgain : t.account.signInWith({ provider: provider.name })}
        </button>
      )}
      {account && unsaved && !signedIn && (
        <span className="text-zinc-500">{t.account.saveFirst}</span>
      )}
      {(!account || signedIn) && props.passwordPossible && (
        <button type="button" onClick={props.onSwitch} className="underline">
          {withoutPassword ? t.account.passwordInstead : t.account.signInInstead({ provider: provider.name })}
        </button>
      )}
    </div>
  );
}

function pickSettings(a: Account): AccountSettings {
  const {
    id: _id,
    hasPassword: _hasPassword,
    authMethod: _authMethod,
    provider: _provider,
    needsSignIn: _needsSignIn,
    senders: _senders,
    authServer: _authServer,
    ...settings
  } = a;
  return settings;
}

function sameSettings(settings: AccountSettings, account: Account): boolean {
  return (Object.keys(settings) as (keyof AccountSettings)[]).every((key) => settings[key] === account[key]);
}

function Result({ name, result }: { name: string; result: ConnectionResult }) {
  return (
    <li className={result.ok ? "text-green-700 dark:text-green-400" : errorText}>
      {result.ok ? `✓ ${t.account.loginWorks({ protocol: name })}` : `✗ ${name}: ${say(result.error)}`}
    </li>
  );
}
