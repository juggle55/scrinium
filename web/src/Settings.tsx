import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type Account, type AccountStatus } from "./api";
import AccountForm from "./AccountForm";
import { mailboxesKey, messagesKey, statusKey } from "./live";
import { colors } from "./presets";
import { errorBox, primaryButton, secondaryButton, warningBox } from "./ui";

export default function Settings() {
  const accounts = useQuery({ queryKey: ["accounts"], queryFn: api.accounts });
  const status = useQuery({ queryKey: ["status"], queryFn: api.status });
  const [editing, setEditing] = useState<number | "new" | null>(null);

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
      {list.length === 0 && <p className="text-sm text-zinc-500">No accounts yet.</p>}
      <ul className="space-y-2">
        {list.map((a) => (
          <AccountRow key={a.id} account={a} noKey={noKey} onEdit={() => setEditing(a.id)} />
        ))}
      </ul>
      <button type="button" disabled={noKey} onClick={() => setEditing("new")} className={primaryButton}>
        Add account
      </button>
      <Reading />
      {status.data && <p className="pt-4 text-xs text-zinc-500">Scrinium {status.data.version}</p>}
    </div>
  );
}

function Reading() {
  const queryClient = useQueryClient();
  const preferences = useQuery({ queryKey: ["preferences"], queryFn: api.preferences });
  const save = useMutation({
    mutationFn: api.updatePreferences,
    onSuccess: (data) => queryClient.setQueryData(["preferences"], data),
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
        <p role="alert" className="text-sm text-red-700 dark:text-red-300">
          That did not work: {save.error.message}
        </p>
      )}
    </section>
  );
}

function AccountRow({ account, noKey, onEdit }: { account: Account; noKey: boolean; onEdit: () => void }) {
  const queryClient = useQueryClient();
  const [confirming, setConfirming] = useState(false);
  const remove = useMutation({
    mutationFn: () => api.deleteAccount(account.id),
    // Also after an error: the account may already be gone.
    onSettled: () => {
      queryClient.invalidateQueries({ queryKey: ["accounts"] });
      queryClient.invalidateQueries({ queryKey: ["status"] });
      queryClient.invalidateQueries({ queryKey: mailboxesKey });
      queryClient.invalidateQueries({ queryKey: messagesKey("unified") });
    },
  });
  const sync = useQuery({ queryKey: statusKey(account.id), queryFn: () => api.accountStatus(account.id) }).data;
  const toggle = useMutation({
    mutationFn: () => api.updateAccount(account.id, { enabled: !account.enabled }),
    onSettled: () => {
      queryClient.invalidateQueries({ queryKey: ["accounts"] });
      queryClient.invalidateQueries({ queryKey: messagesKey("unified") });
    },
  });

  return (
    <li className="rounded-md border border-zinc-200 p-3 dark:border-zinc-800">
      <div className="flex items-center gap-3">
        <span className="h-3 w-3 shrink-0 rounded-full" style={{ backgroundColor: account.color }} />
        <div className="min-w-0 flex-1">
          <p className="truncate text-sm font-medium">{account.displayName}</p>
          <p className="truncate text-xs text-zinc-500">
            {account.email} · {account.imapHost}
          </p>
          {sync && <p className="truncate text-xs text-zinc-500">{describe(sync)}</p>}
        </div>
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
      {!account.hasPassword && !noKey && (
        <p className="mt-2 text-sm text-amber-800 dark:text-amber-300">
          The stored password can't be read with the current key. Edit the account and enter it again.
        </p>
      )}
      {account.hasPassword && sync?.lastError && (
        <p className="mt-2 text-sm text-red-700 dark:text-red-300">
          {sync.lastError}
          {sync.state === "stopped" && " Syncing has stopped; edit the account to try again."}
        </p>
      )}
      {toggle.isError && (
        <p role="alert" className="mt-2 text-sm text-red-700 dark:text-red-300">
          That did not work: {toggle.error.message}
        </p>
      )}
      {confirming && (
        <div role="alert" className="mt-3 flex flex-wrap items-center gap-2 text-sm">
          <span className="flex-1">
            Remove this account from Scrinium? Your mail stays on the server.
            {remove.isError && ` Failed: ${remove.error.message}`}
          </span>
          <button
            type="button"
            disabled={remove.isPending}
            onClick={() => remove.mutate()}
            className="rounded-md bg-red-700 px-3 py-2 font-medium text-white disabled:opacity-60"
          >
            Delete account
          </button>
          <button type="button" onClick={() => setConfirming(false)} className={secondaryButton}>
            Keep
          </button>
        </div>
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
