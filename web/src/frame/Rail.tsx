import { useMutation, useQueries, useQuery } from "@tanstack/react-query";
import { notify } from "../actions";
import { api, type Account, type AccountStatus } from "../api";
import { say, t } from "../i18n";
import { accountPath, type Part } from "../place.ts";
import { accountsQuery, accountStatusQuery, calendarsQuery, davAccountQuery, mailboxesQuery, viewsQuery } from "../queries";
import { navigate, openDrawer } from "../router";
import { Avatar } from "../ui/Avatar";
import { moveFocus } from "../ui/focus.ts";
import { RailItem, RailLine } from "../ui/RailItem";

/** What is unread in all inboxes. */
export const useUnread = () => useQuery(viewsQuery).data?.find((v) => v.view === "inbox")?.unread ?? 0;

/** The states of all accounts, by their id. */
export function useStatuses(): Map<number, AccountStatus> {
  const accounts = useQuery(accountsQuery).data ?? [];
  const all = useQueries({ queries: accounts.map((a) => accountStatusQuery(a.id)) });
  return new Map(all.flatMap(({ data }) => (data ? [[data.accountId, data]] : [])));
}

/** Whether the user has to do something about an account, or wait. */
export const hasProblem = (status?: AccountStatus) => status?.state === "stopped" || status?.state === "retrying";

export const nameAndAddress = ({ displayName, email }: Account) => (displayName === email ? email : `${displayName}, ${email}`);

type AccountsProps = {
  /** The id of the account that is chosen, or 0 for all. Missing outside of the mail. */
  chosen?: number;
  /** In the drawer, which stays open to show the folders of the account. */
  inRow?: boolean;
  /** In the rail, only one button is a stop for the Tab key. */
  stops?: boolean;
};

/** All accounts together, and one button for each. */
export function Accounts({ chosen, inRow = false, stops = true }: AccountsProps) {
  const accounts = useQuery(accountsQuery).data ?? [];
  const mailboxes = useQuery(mailboxesQuery).data;
  const statuses = useStatuses();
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
            <Avatar initials={/[\p{L}\p{N}]/u.exec(a.displayName)?.[0].toUpperCase() ?? "?"} color={a.color} size={inRow ? 44 : 40} className={a.enabled ? "" : "opacity-50"} />
          </RailItem>
        );
      })}
      {/* Below a line, what others share comes here (M12). */}
    </>
  );
}

/** The narrow bar on the left. Tab leads to what is chosen, and the arrow keys to the rest. */
export function Rail({ part, chosen }: { part: Part; chosen?: number }) {
  const statuses = useStatuses();
  const login = !!useQuery(davAccountQuery).data?.username;
  const calendars = useQuery({ ...calendarsQuery, enabled: login }).data;
  const refresh = useMutation({
    // The calendars, too: the button is also there.
    mutationFn: () => Promise.all([api.refreshAccounts(), ...(login ? [api.refreshCalendars(), api.refreshAddressBooks()] : [])]),
    onError: (err) => notify(t.thatFailed({ reason: err.message }), true),
  });
  const syncing = calendars?.status?.state === "syncing" || [...statuses.values()].some((s) => s.state === "syncing");
  const page = (name: Exclude<Part, "mail">) => (
    <RailItem icon={name} tone={name === "settings" ? "plain" : name} label={t.pages[name]} current={part === name} tabIndex={part === name ? undefined : -1} onClick={() => navigate(`/${name}`)} />
  );
  return (
    <nav aria-label={t.frame.rail} onKeyDown={moveFocus} className="flex w-16 shrink-0 flex-col items-center gap-1.5 border-r border-line bg-surface-rail pt-3 pb-3 box-content [&>span]:my-0.5">
      <RailItem icon="refresh" label={t.frame.refresh} busy={syncing || refresh.isPending} tabIndex={-1} onClick={() => refresh.mutate()} />
      <RailLine />
      <div className="-mt-0.5 flex min-h-0 w-full shrink flex-col gap-1.5 overflow-x-hidden overflow-y-auto py-1 [scrollbar-width:none] [&>*]:shrink-0">
        <Accounts chosen={chosen} stops={false} />
      </div>
      <div className="flex-1" />
      {page("calendar")}
      {page("contacts")}
      <RailLine />
      {page("settings")}
    </nav>
  );
}
