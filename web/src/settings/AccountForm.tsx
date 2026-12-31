import { useRef, useState, type FormEvent } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { buttonOf, pictureOf } from "../accounts.ts";
import { api, ApiError, type Account, type ConnectionResult, type DAVSettings, type FoundMailServer, type MailSettings, type Provider, type Security, type ServerText } from "../api";
import ColorPicker from "../ColorPicker";
import SymbolPicker from "../SymbolPicker";
import { say, t } from "../i18n";
import { appPasswordOf, cleanPassword, domainOf, isNoAppPassword, oauthProvider, presetBehind, presetOf, presets } from "../presets";
import { accountsQuery, providersQuery, reloadAccounts, statusQuery } from "../queries";
import { useSignIn } from "../signIn";
import { Button } from "../ui/Button";
import { errorBox, errorText, warningBox } from "../ui/classes";
import { Check, Field, Input, Select } from "../ui/Field";
import { useAskFirst } from "../unsaved";
import { davLoginMoves, davOf, hasOf, mailLoginMoves, mailOf, same, type Has, type Settings } from "./accountSettings.ts";
import { AccountTrouble } from "./AccountTrouble";
import DavFields from "./DavFields";
import { MicrosoftMissing, ProviderSteps } from "./ProviderSteps";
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
  /** The user has chosen the provider or its servers, so the address decides no more. */
  const [byHand, setByHand] = useState(false);
  /** What the name server has said about the domain of the address, with the provider behind it. */
  const [asked, setAsked] = useState<{ domain: string; preset: number; servers: boolean }>();
  // Choosing a provider is no input that could be lost.
  const [before] = useState({ name: account?.name ?? "", color: account?.color ?? nextColor, icon: account?.icon ?? "", readOnly: account?.readOnly ?? false });
  const [common, setCommon] = useState(before);
  /** See SymbolPicker. */
  const [newPicture, setNewPicture] = useState<string>();
  // It comes by itself, a moment before saving learns of it. See ContactForm.
  const latestPicture = useRef(newPicture);
  latestPicture.current = newPicture;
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

  const passwords = { password: (withMail && cleanPassword(mail.imapHost, password)) || undefined, davPassword: (settings.dav && !settings.dav.mailLogin && davPassword) || undefined };
  const test = useMutation({
    mutationFn: () => api.testAccount({ enabled: account?.enabled ?? true, ...settings, ...passwords, accountId: account?.id }),
  });
  const save = useMutation({
    mutationFn: (now: Settings) => (account ? api.updateAccount(account.id, { ...now, ...passwords, newPicture: latestPicture.current }) : api.createAccount({ enabled: true, ...now, ...passwords, newPicture: latestPicture.current })),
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
    if (dav.address === (presets[preset].dav?.address ?? "")) {
      changeDav({ address: "", contactsAddress: undefined, alsoTo: undefined, ...presets[index].dav });
    }
  }

  /** Those at which someone can sign in only have mail. */
  const possible = (index: number, what = has) => (what === "mail" || !presets[index].oauth ? index : 0);

  /** Chooses the provider of an address, unless the user has done that. */
  function follow(email: string, what = has, found = asked) {
    const index = possible(presetOf(email) || (found?.domain === domainOf(email) ? found.preset : 0), what);
    // What was found for another domain has to go, too.
    if (!account && !byHand && (index !== preset || (asked?.servers && found?.domain !== domainOf(email)))) {
      setAsked(found?.domain === domainOf(email) ? found : undefined);
      choosePreset(index);
    }
  }

  const look = useMutation({
    mutationFn: (domain: string) => api.findMailServer({ of: domain }),
    onSuccess: (found, domain) => latest.current(found, domain),
  });
  /** What to do with an answer, by what is in the form when it comes. */
  const latest = useRef<(found: FoundMailServer, domain: string) => void>(undefined!);
  latest.current = (found, domain) => {
    if (byHand || !withMail || domainOf(mail.email) !== domain) {
      return;
    }
    const known = { domain, preset: presetBehind(found), servers: false };
    if (!known.preset && (found.imap || found.smtp)) {
      const { imap, smtp } = found;
      changeMail({
        ...(imap && { imapHost: imap.host, imapPort: imap.port, imapSecurity: imap.security }),
        ...(smtp && { smtpHost: smtp.host, smtpPort: smtp.port, smtpSecurity: smtp.security }),
      });
      known.servers = true;
    }
    setAsked(known);
    follow(mail.email, has, known);
  };

  /** Asks the name server about a domain that Scrinium does not know, once the address is entered. */
  function lookBehind() {
    const domain = domainOf(mail.email);
    if (!account && !byHand && domain && !presetOf(mail.email) && asked?.domain !== domain && !look.isPending) {
      look.mutate(domain);
    }
  }

  function changeHas(next: Has) {
    setHas(next);
    if (!account && possible(preset, next) !== preset) {
      choosePreset(0);
    }
    follow(mail.email, next);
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
    follow(email);
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    resetResults();
    if (newWithoutPassword && provider) {
      const { name, color, icon, readOnly } = common;
      // The provider's page takes the place of this one, and the account is there afterwards.
      signIn.mutate({ provider, body: { email: mail.email, name, color, icon, readOnly, newPicture }, email: mail.email, onLeave: saved, onSignedIn: onDone });
    } else if (!account && withMail) {
      // A wrong password would only show later, in the list, where nothing helps with it.
      test.mutate(undefined, { onSuccess: ({ imap, smtp }) => (imap?.ok === false || smtp?.ok === false ? steps.current?.scrollIntoView({ block: "nearest" }) : save.mutate(settings)) });
    } else {
      save.mutate(settings);
    }
  }

  const { name: providerName, oauth, oauthOnly: noPasswords, appPassword, steps: beforePassword, signInSteps } = presets[preset];
  /** A new account at a provider whose servers are known. */
  const known = !account && withMail && preset > 0;
  /** Nobody can sign in there yet. */
  const missing = known && !!noPasswords && !!providers.data && !provider;
  const todo = !known || missing ? undefined : withoutPassword ? signInSteps : beforePassword;
  const steps = useRef<HTMLElement>(null);
  const failed = !account && [test.data?.imap, test.data?.smtp].some((r) => r?.ok === false);
  /** The address belongs to a provider of which only the mail can be used. */
  const onlyMail = !account && has === "both" ? presets[presetOf(mail.email) || (asked?.domain === domainOf(mail.email) ? asked.preset : 0)] : undefined;
  const [left, setLeft] = useState(false);
  const wrongKind = left && withMail && !withoutPassword && isNoAppPassword(mail.imapHost, password);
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

  const accountName = (
    <Field label={t.account.name}>
      <Input maxLength={100} placeholder={(withMail && mail.email) || t.account.nameExamples} value={common.name} onChange={(e) => change({ name: e.target.value })} />
    </Field>
  );
  const userName = (
    <Field label={t.userName}>
      <Input required autoComplete="off" autoCapitalize="none" value={mail.username} onChange={(e) => changeMail({ username: e.target.value })} />
    </Field>
  );
  const changeServers = (patch: Partial<MailSettings>) => {
    setByHand(true);
    changeMail(patch);
  };
  const servers = (
    <>
      <ServerFields
        title={t.account.incoming}
        host={mail.imapHost}
        port={mail.imapPort}
        security={mail.imapSecurity}
        ports={{ tls: 993, starttls: 143, none: 143 }}
        onChange={(s) => changeServers({ imapHost: s.host, imapPort: s.port, imapSecurity: s.security as Security })}
      />
      {!common.readOnly && (
        <ServerFields
          title={t.account.outgoing}
          host={mail.smtpHost}
          port={mail.smtpPort}
          security={mail.smtpSecurity}
          ports={{ tls: 465, starttls: 587, none: 25 }}
          onChange={(s) => changeServers({ smtpHost: s.host, smtpPort: s.port, smtpSecurity: s.security as Security })}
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
  );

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
          {withMail && (
            <div className="grid gap-4 @lg:grid-cols-2">
              <Field label={t.account.email}>
                <Input
                  type="email"
                  required
                  autoFocus={!account}
                  disabled={signedIn && withoutPassword}
                  autoComplete="off"
                  value={mail.email}
                  onChange={(e) => changeEmail(e.target.value)}
                  onBlur={lookBehind}
                />
              </Field>
              {account ? (
                accountName
              ) : (
                <Field label={t.account.provider}>
                  <Select
                    value={preset}
                    onChange={(e) => {
                      setByHand(true);
                      choosePreset(Number(e.target.value));
                    }}
                  >
                    {presets.map(
                      (p, i) =>
                        possible(i) === i && (
                          <option key={i} value={i}>
                            {p.name || t.account.otherProvider}
                          </option>
                        ),
                    )}
                  </Select>
                </Field>
              )}
            </div>
          )}
          {/* Not as a note of the field, which would be a new one then and lose the focus. */}
          {look.isPending && (
            <p role="status" className="text-13 text-muted">
              {t.account.looking({ domain: look.variables })}
            </p>
          )}
          {onlyMail?.oauth && <p className={warningBox}>{t.account.onlyMail({ name: onlyMail.name })}</p>}
          {!account && has === "mail" && preset === 0 && presets[presetOf(mail.email)].oauthOnly && (
            <p className={warningBox}>{t.account.chooseMicrosoft({ name: presets[presetOf(mail.email)].name })}</p>
          )}
          {missing && <MicrosoftMissing />}
          {todo && <ProviderSteps ref={steps} name={providerName} steps={todo} work={oauth === "google" && !presetOf(mail.email) && asked?.preset === preset} />}

          {(!account || !withMail || !withoutPassword) && (
            <div className="grid gap-4 @lg:grid-cols-2">
              {withMail && !withoutPassword && !missing && (
                <>
                  {!known && userName}
                  <Field label={known && appPassword ? t.account.appPassword : t.password} note={account?.mail?.hasPassword && mailMoves && t.account.passwordAgain}>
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
                      onBlur={() => setLeft(true)}
                    />
                  </Field>
                </>
              )}
              {!(account && withMail) && accountName}
            </div>
          )}
          {wrongKind && (
            <p role="status" className={warningBox}>
              {t.account.noAppPassword({ example: appPasswordOf(mail.imapHost)!.example })}
            </p>
          )}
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

          {!account && withMail && !withoutPassword && !missing && !known && (
            <div className="space-y-6">
              {asked?.servers && !byHand && asked.domain === domainOf(mail.email) && <p className="text-14">{t.account.foundServers({ domain: asked.domain })}</p>}
              {servers}
            </div>
          )}
          {withMail && !withoutPassword && !missing && known && (
            // Something that is missing in there has to show, or the browser could not say so. Safari does not always go to it
            // by itself, because it was hidden a moment ago.
            <details
              onInvalidCapture={(e) => {
                if (!e.currentTarget.open) {
                  e.currentTarget.open = true;
                  (e.target as HTMLElement).focus();
                }
              }}
            >
              <summary className="min-h-11 cursor-pointer py-2.5 text-15 font-semibold">{t.account.servers}</summary>
              <div className="space-y-6 pt-1">
                {userName}
                {servers}
              </div>
            </details>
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

          {/* For an account that is there, they seldom matter. */}
          {account && withMail && !withoutPassword && <div className="space-y-6">{servers}</div>}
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
        {failed && todo && <p className="max-w-180 text-14">{t.account.seeSteps({ name: providerName })}</p>}
        {error && (
          <p role="alert" className={`max-w-180 ${errorBox}`}>
            {error.message}
          </p>
        )}
        <div className="@container flex max-w-180 flex-wrap justify-end gap-2">
          {failed && (
            <Button disabled={busy} onClick={(e) => e.currentTarget.form!.reportValidity() && save.mutate(settings)} className="mr-auto">
              {t.account.saveAnyway}
            </Button>
          )}
          {!newWithoutPassword && !missing && !failed && (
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
          <Button kind="main" type="submit" disabled={busy || missing}>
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
