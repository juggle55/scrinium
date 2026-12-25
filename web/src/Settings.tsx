import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import AccountForm from "./AccountForm";
import Appearance from "./Appearance";
import AppSettings from "./AppSettings";
import { api, type Account, type AccountStatus, type User } from "./api";
import DavSettings from "./DavSettings";
import ImportExport from "./ImportExport";
import ImageSettings from "./ImageSettings";
import LoginSettings from "./LoginSettings";
import NotificationSettings from "./NotificationSettings";
import Senders from "./Senders";
import { fullDateTime } from "./format";
import { say, t } from "./i18n";
import { ConfirmRemoval, Failure, Lock, Marked } from "./parts";
import { permissionPage } from "./presets";
import { accountsQuery, accountStatusQuery, localesQuery, outboxQuery, preferencesQuery, providersQuery, reloadAccounts, statusQuery } from "./queries";
import { setUser } from "./session";
import { Button } from "./ui/Button";
import { Dot } from "./ui/Dot";
import { nextColor as pickColor } from "./themes/data.ts";
import { useSignIn, useSignInResult } from "./signIn";
import { errorBox, errorText, field, primaryButton, secondaryButton, warningBox } from "./ui/classes";

export default function Settings({ user }: { user: User }) {
  const accounts = useQuery(accountsQuery);
  const status = useQuery(statusQuery);
  const [editing, setEditing] = useState<number | "new" | null>(null);
  const [senders, setSenders] = useState<number | null>(null);
  const { result: signedIn, dismiss } = useSignInResult();

  function edit(what: number | "new") {
    dismiss();
    setEditing(what);
  }

  if (accounts.isPending) {
    return null;
  }
  if (accounts.isError) {
    return <p className={errorBox}>{t.settings.accountsFailed({ reason: accounts.error.message })}</p>;
  }

  const list = accounts.data;
  const edited = list.find((a) => a.id === editing);
  if (edited || editing === "new") {
    return (
      <AccountForm
        key={editing}
        account={edited}
        nextColor={pickColor(list.map((a) => a.color))}
        onDone={() => setEditing(null)}
      />
    );
  }

  const sending = list.find((a) => a.id === senders);
  if (sending) {
    return <Senders key={sending.id} account={sending} onDone={() => setSenders(null)} />;
  }

  const noKey = status.data?.hasSecretKey === false;
  return (
    <div className="space-y-4">
      <h2 className="text-16 font-semibold">{t.settings.accounts}</h2>
      {noKey && (
        <p className={warningBox}>
          <Marked text={t.settings.noKey} />
        </p>
      )}
      {signedIn?.error && (
        <p role="alert" className={errorBox}>
          {t.settings.signInFailed({ reason: say(signedIn.error) })}
        </p>
      )}
      {signedIn && !signedIn.error && (
        <p role="status" className="text-14 text-success">
          ✓ {t.settings.signedIn}
        </p>
      )}
      {list.length === 0 && <p className="text-14 text-muted">{t.settings.noAccounts}</p>}
      <ul className="space-y-2">
        {list.map((a) => (
          <AccountRow
            key={a.id}
            account={a}
            noKey={noKey}
            onEdit={() => edit(a.id)}
            onSenders={() => {
              dismiss();
              setSenders(a.id);
            }}
          />
        ))}
      </ul>
      <button type="button" disabled={noKey} onClick={() => edit("new")} className={primaryButton}>
        {t.settings.addAccount}
      </button>
      <Appearance />
      <Preferences />
      <ImageSettings accounts={list} />
      <DavSettings />
      <ImportExport />
      <AppSettings />
      <NotificationSettings accounts={list} />
      <LoginSettings />
      <LogOut user={user} />
      {status.data && <p className="pt-4 text-12 text-muted">Scrinium {status.data.version}</p>}
    </div>
  );
}

/** Also in the menu above the folders, which phones do not have. */
function LogOut({ user }: { user: User }) {
  const logout = useMutation({ mutationFn: api.logout, onSuccess: () => setUser(null) });
  return (
    <section className="space-y-3 pt-6 text-14">
      <p>{t.frame.loggedIn({ name: user.name })}</p>
      <Button disabled={logout.isPending} onClick={() => logout.mutate()}>
        {t.login.logOut}
      </Button>
      {logout.isError && <Failure>{t.thatFailed({ reason: logout.error.message })}</Failure>}
    </section>
  );
}

function Preferences() {
  const queryClient = useQueryClient();
  const preferences = useQuery(preferencesQuery);
  const locales = useQuery(localesQuery);
  const save = useMutation({
    mutationFn: api.updatePreferences,
    onSuccess: (data) => queryClient.setQueryData(preferencesQuery.queryKey, data),
  });
  if (!preferences.data) {
    return null;
  }
  return (
    <section className="space-y-2 pt-6">
      <h2 className="text-16 font-semibold">{t.settings.language}</h2>
      <select
        aria-label={t.settings.language}
        className={`${field} !mt-0 max-w-60`}
        value={preferences.data.language}
        disabled={save.isPending}
        onChange={(e) => save.mutate({ language: e.target.value })}
      >
        <option value="">{t.settings.automatic}</option>
        {locales.data?.map(({ code, name }) => (
          <option key={code} value={code} lang={code}>
            {name}
          </option>
        ))}
      </select>
      <p className="text-14 text-muted">{t.settings.languageNote}</p>
      <h2 className="pt-4 text-16 font-semibold">{t.settings.reading}</h2>
      <label className="flex items-center gap-2 text-14">
        <input
          type="checkbox"
          checked={preferences.data.markSeenOnOpen}
          disabled={save.isPending}
          onChange={(e) => save.mutate({ markSeenOnOpen: e.target.checked })}
        />
        {t.settings.markSeen}
      </label>
      <label className="flex items-center gap-2 text-14">
        <input
          type="checkbox"
          checked={preferences.data.conversations}
          disabled={save.isPending}
          onChange={(e) => save.mutate({ conversations: e.target.checked })}
        />
        {t.settings.conversations}
      </label>
      <p className="pl-5 text-14 text-muted">{t.settings.conversationsNote}</p>
      <h2 className="pt-4 text-16 font-semibold">{t.settings.writing}</h2>
      <label className="flex items-center gap-2 text-14">
        <input
          type="checkbox"
          checked={preferences.data.formatting}
          disabled={save.isPending}
          onChange={(e) => save.mutate({ formatting: e.target.checked })}
        />
        {t.settings.formatting}
      </label>
      <p className="pl-5 text-14 text-muted">{t.settings.formattingNote}</p>
      <label className="flex flex-wrap items-center gap-2 text-14">
        {t.settings.undo}
        <select
          className={`${field} !mt-0 !w-auto`}
          value={preferences.data.undoSeconds}
          disabled={save.isPending}
          onChange={(e) => save.mutate({ undoSeconds: Number(e.target.value) })}
        >
          {[0, 5, 10, 20, 30].map((n) => (
            <option key={n} value={n}>
              {n === 0 ? t.settings.undoOff : t.settings.undoSeconds({ n })}
            </option>
          ))}
        </select>
      </label>
      <p className="text-14 text-muted">{t.settings.undoNote}</p>
      {save.isError && (
        <Failure>
          {t.thatFailed({ reason: save.error.message })}
        </Failure>
      )}
    </section>
  );
}

type AccountRowProps = { account: Account; noKey: boolean; onEdit: () => void; onSenders: () => void };

function AccountRow({ account, noKey, onEdit, onSenders }: AccountRowProps) {
  const [confirming, setConfirming] = useState(false);
  const remove = useMutation({
    mutationFn: () => api.deleteAccount(account.id),
    // Also after an error: the account may already be gone.
    onSettled: () => void reloadAccounts(),
  });
  const sync = useQuery(accountStatusQuery(account.id)).data;
  const toggle = useMutation({
    mutationFn: () => api.updateAccount(account.id, { enabled: !account.enabled }),
    onSettled: () => void reloadAccounts(),
  });

  const nameless = !account.readOnly && account.senders.find((s) => s.main && s.needsName);
  const stayNameless = useMutation({
    mutationFn: (id: number) => api.updateSender(account.id, id, { name: "" }),
    onSettled: () => void reloadAccounts(),
  });

  const stuck = useQuery(outboxQuery).data?.filter((i) => i.accountId === account.id && i.blocked) ?? [];

  const signIn = useSignIn();
  const { before: beforeLink, link, after: afterLink } = t.settings.permissionStays;
  const { provider } = account;
  const providers = useQuery({ ...providersQuery, enabled: !!provider });
  const canSignIn = !!providers.data?.some((p) => p.id === provider);

  return (
    <li className="rounded-control border border-line p-3">
      <div className="flex flex-wrap items-center gap-3">
        <Dot color={account.color} size={12} />
        <div className="min-w-0 flex-1">
          <p className="flex items-center gap-2 text-14 font-medium">
            <span className="min-w-0 truncate">{account.displayName}</span>
            {account.readOnly && <Lock label={t.account.isReadOnly} />}
          </p>
          <p className="truncate text-12 text-muted">
            {account.email} · {account.imapHost}
          </p>
          {sync && <p className="text-12 text-muted">{describe(sync)}</p>}
        </div>
        <div className="flex w-full flex-wrap gap-2">
          <button type="button" disabled={toggle.isPending} onClick={() => toggle.mutate()} className={secondaryButton}>
            {account.enabled ? t.settings.pause : t.settings.resume}
          </button>
          {!account.readOnly && (
            <button type="button" onClick={onSenders} className={secondaryButton}>
              {t.senders.open}
            </button>
          )}
          <button type="button" onClick={onEdit} className={secondaryButton}>
            {t.edit}
          </button>
          <button type="button" onClick={() => setConfirming(true)} disabled={confirming} className={secondaryButton}>
            {t.delete}
          </button>
        </div>
      </div>
      {nameless && (
        <div className="mt-2 flex flex-wrap items-center gap-2 text-14">
          <span className="flex-1 text-warning max-md:basis-full">{t.senders.nameMissing}</span>
          <button type="button" onClick={onSenders} className={secondaryButton}>
            {t.senders.enterName}
          </button>
          <button
            type="button"
            disabled={stayNameless.isPending}
            onClick={() => stayNameless.mutate(nameless.id)}
            className={secondaryButton}
          >
            {t.senders.withoutName}
          </button>
        </div>
      )}
      {stayNameless.isError && <Failure className="mt-2">{t.thatFailed({ reason: stayNameless.error.message })}</Failure>}
      {account.authMethod === "password" && !account.hasPassword && !noKey && (
        <p className="mt-2 text-14 text-warning">
          {t.passwordUnreadable} {t.settings.passwordAgain}
        </p>
      )}
      {(account.hasPassword || provider) && sync?.lastError && (
        <p className={`mt-2 text-14 ${errorText}`}>
          {say(sync.lastError)}
          {sync.state === "stopped" && !provider && ` ${t.settings.syncStopped}`}
        </p>
      )}
      {provider && canSignIn && (account.needsSignIn || sync?.state === "stopped") && (
        <button
          type="button"
          disabled={noKey || signIn.isPending}
          onClick={() => signIn.mutate({ provider, body: { accountId: account.id } })}
          className={`mt-2 ${primaryButton}`}
        >
          {t.settings.signInAgain}
        </button>
      )}
      {stuck.length > 0 && (
        <p role="status" className="mt-2 text-14 text-warning">
          {t.settings.scheduledStuck({ n: stuck.length })} {stuck.map((i) => i.subject || t.noSubject).join(", ")}
        </p>
      )}
      {signIn.isError && (
        <Failure className="mt-2">
          {t.thatFailed({ reason: signIn.error.message })}
        </Failure>
      )}
      {toggle.isError && (
        <Failure className="mt-2">
          {t.thatFailed({ reason: toggle.error.message })}
        </Failure>
      )}
      {confirming && (
        <ConfirmRemoval button={t.settings.deleteAccount} removal={remove} onKeep={() => setConfirming(false)}>
          {t.settings.reallyDelete}
          {permissionPage(account) && (
            <>
              {" "}
              {beforeLink}
              <a href={permissionPage(account)} target="_blank" rel="noreferrer" className="underline">
                {link}
              </a>
              {afterLink}
            </>
          )}
        </ConfirmRemoval>
      )}
    </li>
  );
}

function describe({ state, lastSuccess }: AccountStatus): string {
  const last = lastSuccess ? t.settings.lastSynced({ time: fullDateTime(lastSuccess) }) : t.settings.neverSynced;
  return `${t.settings.states[state]}, ${last}`;
}
