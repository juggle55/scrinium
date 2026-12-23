import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import AccountForm from "./AccountForm";
import { api, type Account, type AccountStatus } from "./api";
import CalendarSettings from "./CalendarSettings";
import { say } from "./i18n";
import { ConfirmRemoval, Failure } from "./parts";
import { colors, permissionPage } from "./presets";
import { accountsQuery, accountStatusQuery, preferencesQuery, providersQuery, reloadAccounts, statusQuery } from "./queries";
import { useSignIn, useSignInResult } from "./signIn";
import { errorBox, errorText, primaryButton, secondaryButton, warningBox } from "./ui";

export default function Settings() {
  const accounts = useQuery(accountsQuery);
  const status = useQuery(statusQuery);
  const [editing, setEditing] = useState<number | "new" | null>(null);
  const { result: signedIn, dismiss } = useSignInResult();

  function edit(what: number | "new") {
    dismiss();
    setEditing(what);
  }

  if (accounts.isPending) {
    return null;
  }
  if (accounts.isError) {
    return <p className={errorBox}>Can't load your accounts: {accounts.error.message}</p>;
  }

  const list = accounts.data;
  const edited = list.find((a) => a.id === editing);
  if (edited || editing === "new") {
    return (
      <AccountForm
        key={editing}
        account={edited}
        nextColor={colors.find((c) => !list.some((a) => a.color === c)) ?? colors[0]}
        onDone={() => setEditing(null)}
      />
    );
  }

  const noKey = status.data?.hasSecretKey === false;
  return (
    <div className="space-y-4">
      <h2 className="text-base font-semibold">Mail accounts</h2>
      {noKey && (
        <p className={warningBox}>
          Scrinium has no secret key, so it cannot store or read mail passwords. Create one with{" "}
          <code>scrinium keygen</code> and set <code>SCRINIUM_SECRET_KEY_FILE</code>; the README explains how.
        </p>
      )}
      {signedIn?.error && (
        <p role="alert" className={errorBox}>
          Signing in did not work. {say(signedIn.error)}
        </p>
      )}
      {signedIn && !signedIn.error && (
        <p role="status" className="text-sm text-green-700 dark:text-green-400">
          ✓ You are signed in.
        </p>
      )}
      {list.length === 0 && <p className="text-sm text-zinc-500">No accounts yet.</p>}
      <ul className="space-y-2">
        {list.map((a) => (
          <AccountRow key={a.id} account={a} noKey={noKey} onEdit={() => edit(a.id)} />
        ))}
      </ul>
      <button type="button" disabled={noKey} onClick={() => edit("new")} className={primaryButton}>
        Add account
      </button>
      <Reading />
      <CalendarSettings />
      {status.data && <p className="pt-4 text-xs text-zinc-500">Scrinium {status.data.version}</p>}
    </div>
  );
}

function Reading() {
  const queryClient = useQueryClient();
  const preferences = useQuery(preferencesQuery);
  const save = useMutation({
    mutationFn: api.updatePreferences,
    onSuccess: (data) => queryClient.setQueryData(preferencesQuery.queryKey, data),
  });
  if (!preferences.data) {
    return null;
  }
  return (
    <section className="space-y-2 pt-6">
      <h2 className="text-base font-semibold">Reading</h2>
      <label className="flex items-center gap-2 text-sm">
        <input
          type="checkbox"
          checked={preferences.data.markSeenOnOpen}
          disabled={save.isPending}
          onChange={(e) => save.mutate({ markSeenOnOpen: e.target.checked })}
        />
        Mark messages as read when I open them
      </label>
      {save.isError && (
        <Failure>
          That did not work: {save.error.message}
        </Failure>
      )}
    </section>
  );
}

function AccountRow({ account, noKey, onEdit }: { account: Account; noKey: boolean; onEdit: () => void }) {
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

  const signIn = useSignIn();
  const { provider } = account;
  const providers = useQuery({ ...providersQuery, enabled: !!provider });
  const canSignIn = !!providers.data?.some((p) => p.id === provider);

  return (
    <li className="rounded-md border border-zinc-200 p-3 dark:border-zinc-800">
      <div className="flex items-center gap-3 max-md:flex-wrap">
        <span className="h-3 w-3 shrink-0 rounded-full" style={{ backgroundColor: account.color }} />
        <div className="min-w-0 flex-1">
          <p className="truncate text-sm font-medium">{account.displayName}</p>
          <p className="truncate text-xs text-zinc-500">
            {account.email} · {account.imapHost}
          </p>
          {sync && <p className="truncate text-xs text-zinc-500">{describe(sync)}</p>}
        </div>
        <div className="contents max-md:flex max-md:w-full max-md:flex-wrap max-md:gap-2">
          <button type="button" disabled={toggle.isPending} onClick={() => toggle.mutate()} className={secondaryButton}>
            {account.enabled ? "Pause" : "Resume"}
          </button>
          <button type="button" onClick={onEdit} className={secondaryButton}>
            Edit
          </button>
          <button type="button" onClick={() => setConfirming(true)} disabled={confirming} className={secondaryButton}>
            Delete
          </button>
        </div>
      </div>
      {account.authMethod === "password" && !account.hasPassword && !noKey && (
        <p className="mt-2 text-sm text-amber-800 dark:text-amber-300">
          The stored password can't be read with the current key. Edit the account and enter it again.
        </p>
      )}
      {(account.hasPassword || provider) && sync?.lastError && (
        <p className={`mt-2 text-sm ${errorText}`}>
          {say(sync.lastError)}
          {sync.state === "stopped" && !provider && " Syncing has stopped; edit the account to try again."}
        </p>
      )}
      {provider && canSignIn && (account.needsSignIn || sync?.state === "stopped") && (
        <button
          type="button"
          disabled={noKey || signIn.isPending}
          onClick={() => signIn.mutate({ provider, body: { accountId: account.id } })}
          className={`mt-2 ${primaryButton}`}
        >
          Sign in again
        </button>
      )}
      {signIn.isError && (
        <Failure className="mt-2">
          That did not work: {signIn.error.message}
        </Failure>
      )}
      {toggle.isError && (
        <Failure className="mt-2">
          That did not work: {toggle.error.message}
        </Failure>
      )}
      {confirming && (
        <ConfirmRemoval button="Delete account" removal={remove} onKeep={() => setConfirming(false)}>
          Remove this account from Scrinium? Your mail stays on the server.
          {permissionPage(account) && (
            <>
              {" "}
              Scrinium forgets its access, but the permission itself stays until you{" "}
              <a href={permissionPage(account)} target="_blank" rel="noreferrer" className="underline">
                remove it at the provider
              </a>
              .
            </>
          )}
        </ConfirmRemoval>
      )}
    </li>
  );
}

function describe({ state, lastSuccess }: AccountStatus): string {
  const last = lastSuccess ? `last synced ${new Date(lastSuccess).toLocaleString()}` : "never synced";
  const states = {
    syncing: "Syncing",
    idle: "Up to date",
    retrying: "Will try again soon",
    stopped: "Stopped",
    paused: "Paused",
  };
  return `${states[state]}, ${last}`;
}
