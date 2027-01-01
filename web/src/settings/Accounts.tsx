import { useId, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { buttonOf } from "../accounts.ts";
import { showDialog } from "../actions";
import { api, type Account, type AccountStatus, type DAVAccountStatus } from "../api";
import { fullDate, fullDateTime } from "../format";
import { say, t } from "../i18n";
import { ConfirmRemoval, Failure, Lock, Marked } from "../parts";
import { accountsQuery, endedSharesQuery, outboxQuery, reloadAccounts, reloadShares, statusQuery } from "../queries";
import { queryClient } from "../session";
import { useSignInResult } from "../signIn";
import { Avatar } from "../ui/Avatar";
import { Button } from "../ui/Button";
import { errorBox, warningBox } from "../ui/classes";
import { IconButton } from "../ui/IconButton";
import { Menu } from "../ui/Menu";
import { useSorting, type Sorting } from "../ui/useSorting";
import { AccountTrouble, useDavStatus, useMailStatus } from "./AccountTrouble";
import { accountPath, rulesPath, sendersPath } from "./areas.ts";
import { replyText, stateOf } from "../rules.ts";
import { useNow } from "../calendar/shown";
import { nameless } from "./attention";
import { openBelow } from "./leave";
import { permissionPage } from "../presets";
import { card } from "./Section";

/** All accounts with their state. Their forms and addresses are pages of their own. */
export default function Accounts() {
  const accounts = useQuery(accountsQuery);
  const noKey = useQuery(statusQuery).data?.hasSecretKey === false;
  const signedIn = useSignInResult();
  const sort = useMutation({
    mutationFn: (ids: number[]) => api.sortAccounts({ ids }),
    onSettled: () => void reloadAccounts(),
  });
  const sorting = useSorting(accounts.data?.map((a) => a.id) ?? [], (ids) => {
    // The page does not wait for the server, and a request from before must not turn it back.
    void queryClient.cancelQueries({ queryKey: accountsQuery.queryKey });
    queryClient.setQueryData(accountsQuery.queryKey, (list) => list && ids.flatMap((id) => list.find((a) => a.id === id) ?? []));
    sort.mutate(ids);
  });
  if (accounts.isError) {
    return <p className={errorBox}>{t.settings.accountsFailed({ reason: accounts.error.message })}</p>;
  }
  if (!accounts.data) {
    return null;
  }
  return (
    <div className="space-y-4">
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
        <p role="status" className="text-success">
          ✓ {t.settings.signedIn}
        </p>
      )}
      {accounts.data.length === 0 && <p className="text-muted">{t.settings.noAccounts}</p>}
      {accounts.data.length > 1 && <p className="text-muted">{t.settings.order}</p>}
      <ul className="space-y-3">
        {sorting.order.flatMap((id) => {
          const account = accounts.data.find((a) => a.id === id);
          return account ? <Entry key={id} account={account} sorting={sorting} /> : [];
        })}
      </ul>
      {sort.isError && <Failure>{t.thatFailed({ reason: sort.error.message })}</Failure>}
      <Button kind="main" icon="add" data-entry={accountPath("new")} disabled={noKey} onClick={() => openBelow(accountPath("new"))}>
        {t.settings.addAccount}
      </Button>
    </div>
  );
}

/** Everything that can be done with an account. */
function Entry({ account, sorting }: { account: Account; sorting: Sorting }) {
  const name = useId();
  const [confirming, setConfirming] = useState(false);
  const remove = useMutation({
    mutationFn: () => api.deleteAccount(account.id),
    // Also after an error: the account may already be gone.
    onSettled: () => void reloadAccounts(),
  });
  const { mail, dav } = account;
  const sync = useMailStatus(account);
  const davStatus = worst(useDavStatus(account));
  const toggle = useMutation({
    mutationFn: () => api.updateAccount(account.id, { enabled: !account.enabled }),
    onSettled: () => void reloadAccounts(),
  });
  const now = useNow();
  const unnamed = nameless(account);
  const stayNameless = useMutation({
    mutationFn: (id: number) => api.updateSender(account.id, id, { name: "" }),
    onSettled: () => void reloadAccounts(),
  });
  const stuck = useQuery(outboxQuery).data?.filter((i) => i.accountId === account.id && i.blocked) ?? [];
  const ended = useQuery(endedSharesQuery).data?.filter((s) => s.accountId === account.id) ?? [];
  const forgetEnded = useMutation({
    mutationFn: () => Promise.all(ended.map((s) => api.forgetEnded(s.id))),
    onSettled: () => reloadShares(),
  });
  const { before: beforeLink, link, after: afterLink } = t.settings.permissionStays;
  const failed = toggle.error ?? stayNameless.error ?? forgetEnded.error;

  return (
    <li {...sorting.item(account.id)} aria-labelledby={name} className={`relative space-y-3 bg-surface-read data-held:z-10 data-held:shadow-float data-held:ring-2 data-held:ring-accent ${card}`}>
      <div className="flex items-center gap-3.5">
        {/* As in the column, but larger. */}
        <Avatar {...buttonOf(account)} size={40} className={account.enabled ? "" : "opacity-50"} />
        <div className="min-w-0 flex-1">
          <h2 id={name} className="flex items-center gap-2 text-15 font-semibold">
            <span className="min-w-0 truncate">{account.name}</span>
            {account.readOnly && <Lock label={t.account.isReadOnly} />}
          </h2>
          <p className="truncate text-13 text-muted">
            {mail ? `${mail.email} · ${mail.imapHost}` : `${dav!.username} · ${hostOf(dav!.address)}`}
          </p>
          {sync && <p className="text-13 text-muted">{describe(sync)}</p>}
          {davStatus && <p className="text-13 text-muted">{mail ? t.settings.davState({ state: describe(davStatus) }) : describe(davStatus)}</p>}
          {mail && stateOf(mail.autoReply, now) !== "off" && (
            <p className="text-13">
              {t.away.heading}: {replyText(mail.autoReply, now)}
            </p>
          )}
        </div>
        {sorting.order.length > 1 && (
          <Menu
            label={t.settings.orderOf({ name: account.name })}
            items={[
              { label: t.rules.up, disabled: sorting.order[0] === account.id, onSelect: () => sorting.move(account.id, -1) },
              { label: t.rules.down, disabled: sorting.order.at(-1) === account.id, onSelect: () => sorting.move(account.id, 1) },
            ]}
            className="self-start"
          >
            {(trigger) => <IconButton {...sorting.handle(account.id)} {...trigger} icon="grip" tone="plain" label={t.settings.orderOf({ name: account.name })} className="cursor-grab touch-none" />}
          </Menu>
        )}
      </div>
      <AccountTrouble account={account} />
      {unnamed && (
        <div className="space-y-2">
          <p className="text-warning">{t.senders.nameMissing}</p>
          <div className="flex flex-wrap gap-2">
            <Button onClick={() => openBelow(sendersPath(account.id))}>{t.senders.enterName}</Button>
            <Button disabled={stayNameless.isPending} onClick={() => stayNameless.mutate(unnamed.id)}>
              {t.senders.withoutName}
            </Button>
          </div>
        </div>
      )}
      {stuck.length > 0 && (
        <p role="status" className="break-words text-warning">
          {t.settings.scheduledStuck({ n: stuck.length })} {stuck.map((i) => i.subject || t.noSubject).join(", ")}
        </p>
      )}
      {ended.length > 0 && (
        <div className="space-y-2">
          {ended.map((s) => (
            <p key={s.id} className="break-words text-warning">
              {t.sharing.ended({ folder: s.folder, name: s.with, since: fullDate(s.since), at: fullDate(s.at) })}
            </p>
          ))}
          <Button disabled={forgetEnded.isPending} onClick={() => forgetEnded.mutate()}>
            {t.sharing.endedRead}
          </Button>
        </div>
      )}
      <div className="flex flex-wrap gap-1.5">
        <Button data-entry={accountPath(account.id)} aria-label={t.account.edit({ name: account.name })} onClick={() => openBelow(accountPath(account.id))}>
          {t.edit}
        </Button>
        <Button disabled={toggle.isPending} onClick={() => toggle.mutate()}>
          {account.enabled ? t.settings.pause : t.settings.resume}
        </Button>
        {mail && !account.readOnly && (
          <Button data-entry={sendersPath(account.id)} onClick={() => openBelow(sendersPath(account.id))}>
            {t.senders.open}
          </Button>
        )}
        {mail && !account.readOnly && (
          <Button data-entry={rulesPath(account.id)} onClick={() => openBelow(rulesPath(account.id))}>
            {t.rules.open}
          </Button>
        )}
        {/* Calendars and address books are shared by themselves. */}
        {mail && (
          <Button aria-label={t.sharing.shareOne({ name: account.name })} onClick={() => showDialog({ kind: "share", target: { kind: "account", id: account.id, name: account.name } })}>
            {t.sharing.share}
          </Button>
        )}
        <IconButton icon="trash" kind="danger" label={t.settings.deleteAccount} disabled={confirming} onClick={() => setConfirming(true)} />
      </div>
      {failed && <Failure>{t.thatFailed({ reason: failed.message })}</Failure>}
      {confirming && (
        <ConfirmRemoval button={t.settings.deleteAccount} removal={remove} onKeep={() => setConfirming(false)}>
          {t.settings.reallyDelete}
          {mail?.hasRules && ` ${t.rules.stayOnServer}`}
          {mail && permissionPage(mail) && (
            <>
              {" "}
              {beforeLink}
              <a href={permissionPage(mail)} target="_blank" rel="noreferrer" className="underline">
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

const hostOf = (address: string) => URL.parse(address)?.host ?? "";

/** What there is to say about calendars and contacts together: the one with trouble, or else the older one. */
function worst(statuses: DAVAccountStatus[]): DAVAccountStatus | undefined {
  const order = ["stopped", "retrying", "syncing", "paused", "idle"];
  return [...statuses].sort((a, b) => order.indexOf(a.state) - order.indexOf(b.state) || a.lastSuccess.localeCompare(b.lastSuccess))[0];
}

function describe({ state, lastSuccess }: Pick<AccountStatus, "state" | "lastSuccess">): string {
  const last = lastSuccess ? t.settings.lastSynced({ time: fullDateTime(lastSuccess) }) : t.settings.neverSynced;
  return `${t.settings.states[state]}, ${last}`;
}
