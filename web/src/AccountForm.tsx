import { useState, type FormEvent, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type Account, type AccountSettings, type ConnectionResult, type Security } from "./api";
import { mailboxesKey, messagesKey } from "./live";
import { colors, isOutlookAddress, microsoft, oauthProvider, presets } from "./presets";
import { useSignIn } from "./signIn";
import { errorBox, field, primaryButton, secondaryButton, warningBox } from "./ui";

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
  const queryClient = useQueryClient();
  const [preset, setPreset] = useState(0);
  const [settings, setSettings] = useState<AccountSettings>(() =>
    account
      ? pickSettings(account)
      : { displayName: "", email: "", color: nextColor, username: "", enabled: true, ...presets[0].servers },
  );
  const [password, setPassword] = useState("");
  // Prefer signing in over an app password where Scrinium is set up for it.
  const [usePassword, setUsePassword] = useState(account?.authMethod === "password");
  const providers = useQuery({ queryKey: ["providers"], queryFn: api.providers });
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
  const unencrypted = settings.imapSecurity === "none" || settings.smtpSecurity === "none";

  const test = useMutation({
    mutationFn: () => api.testAccount({ ...settings, password: password || undefined, accountId: account?.id }),
  });
  const save = useMutation({
    mutationFn: () => {
      const body = { ...settings, password: password || undefined };
      return account ? api.updateAccount(account.id, body) : api.createAccount(body);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ["accounts"] });
      queryClient.invalidateQueries({ queryKey: ["status"] });
      queryClient.invalidateQueries({ queryKey: ["accountStatus"] });
      queryClient.invalidateQueries({ queryKey: mailboxesKey });
      queryClient.invalidateQueries({ queryKey: messagesKey("unified") });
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

  function changeEmail(email: string) {
    // Most providers use the address as user name; follow it until edited.
    change(settings.username === settings.email ? { email, username: email } : { email });
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const submitter = (event.nativeEvent as SubmitEvent).submitter as HTMLButtonElement | null;
    resetResults();
    if (newWithoutPassword && provider) {
      const { email, displayName, color } = settings;
      signIn.mutate({ provider: provider.id, body: { email, displayName, color } });
    } else if (submitter?.value === "test") {
      test.mutate();
    } else {
      save.mutate();
    }
  }

  const busy = test.isPending || save.isPending || signIn.isPending;
  const error = signIn.error ?? save.error ?? test.error;

  return (
    <form onSubmit={submit} className="space-y-5">
      <h2 className="text-base font-semibold">{account ? `Edit ${account.displayName}` : "Add account"}</h2>

      {!account && (
        <Labelled label="Provider">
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
              <option key={p.name} value={i}>
                {p.name}
              </option>
            ))}
          </select>
        </Labelled>
      )}
      {!account && !withoutPassword && presets[preset].hint && <p className={warningBox}>{presets[preset].hint}</p>}
      {!account && preset !== microsoft && isOutlookAddress(settings.email) && (
        <p className={warningBox}>
          Outlook.com accepts no passwords here. Choose “{presets[microsoft].name}” as the provider.
        </p>
      )}

      <div className="grid gap-4 sm:grid-cols-2">
        <Labelled label="Email address">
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
        <Labelled label="Account name">
          <input
            className={field}
            maxLength={100}
            placeholder={settings.email || "Private, Work, ..."}
            value={settings.displayName}
            onChange={(e) => change({ displayName: e.target.value })}
          />
        </Labelled>
        {!withoutPassword && (
          <>
            <Labelled label="User name">
              <input
                className={field}
                required
                autoComplete="off"
                autoCapitalize="none"
                value={settings.username}
                onChange={(e) => change({ username: e.target.value })}
              />
            </Labelled>
            <Labelled label="Password">
              <input
                className={field}
                type="password"
                required={passwordNeeded}
                autoComplete="new-password"
                placeholder={passwordNeeded ? "" : "unchanged"}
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
        <div className="flex flex-wrap items-center gap-3 text-sm">
          {account && (!signedIn || withoutPassword) && (
            <button
              type="button"
              disabled={busy || unsaved}
              onClick={() => signIn.mutate({ provider: provider.id, body: { accountId: account.id } })}
              className={secondaryButton}
            >
              {signedIn ? "Sign in again" : `Sign in with ${provider.name}`}
            </button>
          )}
          {account && unsaved && !signedIn && (
            <span className="text-zinc-500">Save or cancel your changes before signing in.</span>
          )}
          {(!account || signedIn) && !oauthOnly && (
            <button
              type="button"
              onClick={() => {
                setUsePassword(withoutPassword);
                setPassword("");
                resetResults();
              }}
              className="underline"
            >
              {withoutPassword ? "Use an app password instead" : `Sign in with ${provider.name} instead`}
            </button>
          )}
        </div>
      )}
      {account?.hasPassword && connectionChanged && (
        <p className="text-sm text-zinc-500">
          Enter the password again, because it would now be sent to a different server or user name.
        </p>
      )}

      <fieldset>
        <legend className="text-sm font-medium">Colour</legend>
        <div className="mt-2 flex flex-wrap items-center gap-2">
          {colors.map((color) => (
            <button
              key={color}
              type="button"
              aria-label={`Colour ${color}`}
              aria-pressed={settings.color === color}
              onClick={() => change({ color })}
              style={{ backgroundColor: color }}
              className="h-7 w-7 rounded-full ring-offset-2 aria-pressed:ring-2 aria-pressed:ring-zinc-500 dark:ring-offset-zinc-950"
            />
          ))}
          <input
            type="color"
            aria-label="Other colour"
            value={settings.color}
            onChange={(e) => change({ color: e.target.value })}
            className="h-7 w-10"
          />
        </div>
      </fieldset>

      {!withoutPassword && (
        <>
          <ServerFields
            title="Incoming mail (IMAP)"
            host={settings.imapHost}
            port={settings.imapPort}
            security={settings.imapSecurity}
            ports={{ tls: 993, starttls: 143, none: 143 }}
            onChange={(s) => change({ imapHost: s.host, imapPort: s.port, imapSecurity: s.security })}
          />
          <ServerFields
            title="Outgoing mail (SMTP)"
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
            Store sent messages in the Sent folder. Turn this off if they appear there twice.
          </label>
          {unencrypted && (
            <p className={warningBox}>
              Without encryption, anyone on the network can read your password and mail. Use this only for servers on the
              same machine.
            </p>
          )}
        </>
      )}

      {test.data && (
        <ul role="status" className="space-y-1 text-sm">
          <Result name="IMAP" result={test.data.imap} />
          <Result name="SMTP" result={test.data.smtp} />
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
          {newWithoutPassword ? `Sign in with ${provider?.name}` : save.isPending ? "Saving…" : "Save"}
        </button>
        {!newWithoutPassword && (
          <button type="submit" value="test" disabled={busy} className={secondaryButton}>
            {test.isPending ? "Testing…" : "Test connection"}
          </button>
        )}
        <button type="button" onClick={onDone} className={secondaryButton}>
          Cancel
        </button>
      </div>
    </form>
  );
}

function pickSettings(a: Account): AccountSettings {
  const {
    id: _id,
    hasPassword: _hasPassword,
    authMethod: _authMethod,
    provider: _provider,
    needsSignIn: _needsSignIn,
    ...settings
  } = a;
  return settings;
}

function sameSettings(settings: AccountSettings, account: Account): boolean {
  return (Object.keys(settings) as (keyof AccountSettings)[]).every((key) => settings[key] === account[key]);
}

function Labelled({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="block text-sm font-medium">
      {label}
      {children}
    </label>
  );
}

type ServerValue = { host: string; port: number; security: Security };

function ServerFields({
  title,
  ports,
  onChange,
  ...value
}: ServerValue & {
  title: string;
  ports: Record<Security, number>;
  onChange: (value: ServerValue) => void;
}) {
  function changeSecurity(security: Security) {
    // Move to the usual port, unless someone chose an unusual one.
    const usual = Object.values(ports).includes(value.port);
    onChange({ ...value, security, port: usual ? ports[security] : value.port });
  }

  return (
    <fieldset>
      <legend className="text-sm font-medium">{title}</legend>
      <div className="mt-1 grid gap-4 sm:grid-cols-[1fr_6rem_9rem]">
        <Labelled label="Server">
          <input
            className={field}
            required
            autoCapitalize="none"
            value={value.host}
            onChange={(e) => onChange({ ...value, host: e.target.value })}
          />
        </Labelled>
        <Labelled label="Port">
          <input
            className={field}
            type="number"
            required
            min={1}
            max={65535}
            value={value.port || ""}
            onChange={(e) => onChange({ ...value, port: Number(e.target.value) })}
          />
        </Labelled>
        <Labelled label="Encryption">
          <select
            className={field}
            value={value.security}
            onChange={(e) => changeSecurity(e.target.value as Security)}
          >
            <option value="tls">TLS</option>
            <option value="starttls">STARTTLS</option>
            <option value="none">None</option>
          </select>
        </Labelled>
      </div>
    </fieldset>
  );
}

function Result({ name, result }: { name: string; result: ConnectionResult }) {
  return (
    <li className={result.ok ? "text-green-700 dark:text-green-400" : "text-red-700 dark:text-red-300"}>
      {result.ok ? `✓ ${name} login works.` : `✗ ${name}: ${result.error}`}
    </li>
  );
}
