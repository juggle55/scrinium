import { useMutation, useQueries, useQuery } from "@tanstack/react-query";
import { notify } from "../actions";
import { initials } from "../contacts/contacts.ts";
import type { MailAccount } from "../accounts.ts";
import { api, type AccountStatus } from "../api";
import { someSyncing } from "../davStatus";
import { say, t } from "../i18n";
import { accountPath, mailboxPath, type Part } from "../place.ts";
import { mailAccountsQuery, accountStatusQuery, calendarsQuery, davAccountsQuery, mailboxesQuery, viewsQuery } from "../queries";
import { navigate, openDrawer } from "../router";
import { firstFolder, type MailShare } from "../shared.ts";
import { shareLabel } from "../sharing";
import { Avatar } from "../ui/Avatar";
import { moveFocus } from "../ui/focus.ts";
import { useHasTasks } from "../tasks/useTasks.ts";
import { RailItem, RailLine } from "../ui/RailItem";
import { useShares } from "../useShares";

/** What is unread in all inboxes. */
export const useUnread = () => useQuery(viewsQuery).data?.find((v) => v.view === "inbox")?.unread ?? 0;

/** The states of all accounts, by their id. */
export function useStatuses(): Map<number, AccountStatus> {
  const accounts = useQuery(mailAccountsQuery).data ?? [];
  const all = useQueries({ queries: accounts.map((a) => accountStatusQuery(a.id)) });
  return new Map(all.flatMap(({ data }) => (data ? [[data.accountId, data]] : [])));
}

/** Whether the user has to do something about an account, or wait. */
export const hasProblem = (status?: AccountStatus) => status?.state === "stopped" || status?.state === "retrying";

const nameAndAddress = ({ name, mail: { email } }: MailAccount) => (name === email ? email : `${name}, ${email}`);

type AccountsProps = {
  /** The id of the account that is chosen, or 0 for all. Missing outside of the mail. */
  chosen?: number;
  /** What is chosen of the things that others share. */
  share?: MailShare;
  /** In the drawer, which stays open to show the folders of the account. */
  inRow?: boolean;
  /** In the rail, only one button is a stop for the Tab key. */
  stops?: boolean;
};

/** All accounts together, one button for each, and one for everything that others share. */
export function Accounts({ chosen, share, inRow = false, stops = true }: AccountsProps) {
  const accounts = useQuery(mailAccountsQuery).data ?? [];
  const mailboxes = useQuery(mailboxesQuery).data;
  const statuses = useStatuses();
  const shares = useShares();
  const unread = useUnread();
  const choose = (path: string) => {
    navigate(path);
    if (inRow) {
      openDrawer();
    }
  };
  const stop = (current: boolean) => (stops || current ? undefined : -1);
  return (
    <>
      <RailItem
        inRow={inRow}
        icon="inbox"
        label={t.frame.allAccounts}
        current={chosen === 0}
        tabIndex={stop(chosen === 0)}
        count={inRow ? 0 : unread}
        countLabel={t.pages.unread({ n: unread })}
        onClick={() => choose("/")}
      />
      {accounts.map((a) => {
        const status = statuses.get(a.id);
        const label = nameAndAddress(a) + (a.enabled ? "" : `, ${t.pages.paused}`);
        return (
          <RailItem
            key={a.id}
            inRow={inRow}
            label={label}
            current={chosen === a.id}
            tabIndex={stop(chosen === a.id)}
            alert={hasProblem(status) ? say(status?.lastError) : undefined}
            onClick={() => choose(accountPath(a.id, mailboxes))}
          >
            <Avatar initials={/[\p{L}\p{N}]/u.exec(a.name)?.[0].toUpperCase() ?? "?"} color={a.color} size={inRow ? 44 : 40} className={a.enabled ? "" : "opacity-50"} />
          </RailItem>
        );
      })}
      {shares.length > 0 && <RailLine inRow={inRow} />}
      {shares.map((s) => {
        const folder = firstFolder(s, mailboxes);
        const current = share?.id === s.id;
        return (
          <RailItem
            key={`s${s.id}`}
            inRow={inRow}
            label={shareLabel(s)}
            current={current}
            tabIndex={stop(current)}
            alert={s.state === "stopped" ? t.received.states.stopped({ owner: s.owner }) : undefined}
            disabled={!folder}
            onClick={() => folder && choose(mailboxPath(folder.id))}
          >
            <Avatar shared initials={initials({ name: s.owner, firstName: "", lastName: "" })} color={s.color} size={inRow ? 44 : 40} className={s.state === "paused" ? "opacity-50" : ""} />
          </RailItem>
        );
      })}
    </>
  );
}

/** The narrow bar on the left. Tab leads to what is chosen, and the arrow keys to the rest. */
export function Rail({ part, chosen, share }: { part: Part; chosen?: number; share?: MailShare }) {
  const statuses = useStatuses();
  const hasTasks = useHasTasks();
  const login = !!useQuery(davAccountsQuery).data?.length;
  const calendars = useQuery({ ...calendarsQuery, enabled: login }).data;
  const refresh = useMutation({
    // The calendars, too: the button is also there.
    mutationFn: () => Promise.all([api.refreshAccounts(), ...(login ? [api.refreshCalendars(), api.refreshAddressBooks()] : [])]),
    onError: (err) => notify(t.thatFailed({ reason: err.message }), true),
  });
  const syncing = someSyncing(calendars?.statuses) || [...statuses.values()].some((s) => s.state === "syncing");
  const page = (name: Exclude<Part, "mail">) => (
    <RailItem icon={name} tone={name === "settings" ? "plain" : name} label={t.pages[name]} current={part === name} tabIndex={part === name ? undefined : -1} onClick={() => navigate(name === "tasks" ? "/tasks/today" : `/${name}`)} />
  );
  return (
    <nav aria-label={t.frame.rail} onKeyDown={moveFocus} className="flex w-16 shrink-0 flex-col items-center gap-1.5 border-r border-line bg-surface-rail pt-3 pb-3 box-content [&>span]:my-0.5">
      <RailItem icon="refresh" label={t.frame.refresh} busy={syncing || refresh.isPending} tabIndex={-1} onClick={() => refresh.mutate()} />
      <RailLine />
      <div className="-mt-0.5 flex min-h-0 w-full shrink flex-col gap-1.5 overflow-x-hidden overflow-y-auto py-1 [scrollbar-width:none] [&>*]:shrink-0">
        <Accounts chosen={chosen} share={share} stops={false} />
      </div>
      <div className="flex-1" />
      {page("calendar")}
      {(hasTasks || part === "tasks") && page("tasks")}
      {page("contacts")}
      <RailLine />
      {page("settings")}
    </nav>
  );
}
