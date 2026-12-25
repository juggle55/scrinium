import { useEffect } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { defaultSender, isReadOnly } from "./accounts.ts";
import { notify } from "./actions";
import { api, type Account, type Mailbox, type User } from "./api";
import CalendarList from "./calendar/CalendarList";
import AddressBookList from "./contacts/AddressBookList";
import { compose } from "./drafts";
import Drawer, { drawer } from "./Drawer";
import { sortFolders } from "./folders";
import { say, t } from "./i18n";
import { accountsQuery, accountStatusQuery, draftsQuery, mailboxesQuery, outboxQuery } from "./queries";
import { navigate } from "./router";
import { setUser } from "./session";
import { Lock } from "./parts";
import { useShortcuts } from "./shortcuts";
import { errorText, primaryButton } from "./ui";

type Props = {
  user: User;
  /** The entry to highlight. */
  path: string;
  /** The page that is really open, which may be a message in that entry. */
  location: string;
};

/** Next to the page in wide windows, otherwise in a drawer. */
export default function Sidebar({ user, path, location }: Props) {
  const accounts = useQuery(accountsQuery);
  const mailboxes = useQuery(mailboxesQuery);
  const logout = useMutation({ mutationFn: api.logout, onSuccess: () => setUser(null) });

  const drafts = useQuery(draftsQuery);
  const outbox = useQuery(outboxQuery);
  const write = useMutation({ mutationFn: compose });
  // Send from the account whose folder is open, otherwise from the first one.
  const openBox = mailboxes.data?.find((m) => path === `/mailbox/${m.id}`);
  const sender = openBox && !isReadOnly(openBox, accounts.data) ? openBox.accountId : defaultSender(accounts.data);
  const writeNew = () => {
    if (sender === undefined && accounts.data?.length) {
      notify(t.actions.allReadOnly, true);
    }
    if (sender !== undefined && !write.isPending && !window.location.pathname.startsWith("/compose/")) {
      write.mutate({ mode: "new", accountId: sender });
    }
  };
  // There it is a new event or contact.
  useShortcuts(path === "/calendar" || path === "/contacts" ? {} : { c: writeNew });
  const stuck = outbox.data?.some((m) => m.state === "failed" || m.state === "unclear" || m.blocked);

  const enabled = new Set(accounts.data?.filter((a) => a.enabled).map((a) => a.id));
  const unread = (mailboxes.data ?? [])
    .filter((m) => m.role === "inbox" && enabled.has(m.accountId))
    .reduce((sum, m) => sum + m.unread, 0);

  const open = drawer.use();
  useEffect(() => () => drawer.set(false), []); // after logging out
  const content = (
    <>
      <div className="flex h-14 items-center gap-2 px-4">
        <img src="/favicon.svg" alt="" className="h-6 w-6" />
        <span className="font-semibold tracking-tight">Scrinium</span>
      </div>
      {sender !== undefined && (
        <div className="px-2 pb-1">
          <button
            type="button"
            disabled={write.isPending}
            onClick={() => write.mutate({ mode: "new", accountId: sender })}
            className={`${primaryButton} w-full`}
          >
            {write.isError ? t.pages.newMessageFailed : t.pages.newMessage}
          </button>
        </div>
      )}
      <nav className="flex-1 space-y-1 overflow-y-auto px-2 py-2">
        <NavItem label={t.pages.unified} path="/" current={path} count={unread} />
        <NavItem label={t.pages.drafts} path="/drafts" current={path} count={drafts.data?.length} describe={t.pages.draftCount} />
        <NavItem
          label={t.pages.outbox}
          path="/outbox"
          current={path}
          count={outbox.data?.length}
          describe={stuck ? t.pages.stuck : t.pages.waiting}
          alert={stuck}
        />
        <NavItem label={t.pages.calendar} path="/calendar" current={path} />
        <NavItem label={t.pages.contacts} path="/contacts" current={path} />
        <NavItem label={t.pages.settings} path="/settings" current={path} />
        {path === "/calendar" && <CalendarList />}
        {path === "/contacts" && <AddressBookList />}
        {accounts.data?.map((a) => (
          <AccountFolders
            key={a.id}
            account={a}
            mailboxes={mailboxes.data?.filter((m) => m.accountId === a.id) ?? []}
            path={path}
          />
        ))}
      </nav>
      {accounts.data?.length === 0 && (
        <div className="border-t border-zinc-200 px-4 py-3 text-xs text-zinc-500 dark:border-zinc-800">
          {t.pages.noAccounts}
        </div>
      )}
      <div className="flex items-center justify-between gap-2 border-t border-zinc-200 px-4 py-3 text-sm dark:border-zinc-800">
        <span className="truncate" title={user.name}>
          {user.name}
        </span>
        <button
          type="button"
          disabled={logout.isPending}
          onClick={() => logout.mutate()}
          className="shrink-0 text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100"
        >
          {logout.isError ? t.login.logOutFailed : t.login.logOut}
        </button>
      </div>
    </>
  );
  return (
    <>
      <aside className="hidden w-60 shrink-0 flex-col border-r border-zinc-200 bg-zinc-50 md:flex dark:border-zinc-800 dark:bg-zinc-900">
        {content}
      </aside>
      {open && <Drawer location={location}>{content}</Drawer>}
    </>
  );
}

function AccountFolders({ account, mailboxes, path }: { account: Account; mailboxes: Mailbox[]; path: string }) {
  const status = useQuery(accountStatusQuery(account.id)).data;

  return (
    <section aria-label={account.displayName} className="pt-4">
      <h2 className="flex items-center gap-2 px-3 pb-1 text-xs font-medium text-zinc-500">
        <span className="h-2 w-2 shrink-0 rounded-full" style={{ backgroundColor: account.color }} />
        <span className="min-w-0 flex-1 truncate" title={account.email}>
          {account.displayName}
        </span>
        {account.readOnly && <Lock label={t.account.isReadOnly} />}
        {status?.state === "syncing" && <span>{t.pages.syncing}</span>}
        {status?.state === "paused" && <span>{t.pages.paused}</span>}
      </h2>
      {status && (status.state === "stopped" || status.state === "retrying") && (
        <button
          type="button"
          onClick={() => navigate("/settings")}
          className="block w-full rounded-md px-3 py-1 text-left text-xs text-red-700 hover:underline dark:text-red-300"
        >
          {say(status.lastError)}
        </button>
      )}
      {sortFolders(mailboxes).map(({ mailbox, label, depth }) => (
        <NavItem
          key={mailbox.id}
          label={label}
          path={`/mailbox/${mailbox.id}`}
          current={path}
          count={mailbox.unread}
          depth={depth}
          small
        />
      ))}
    </section>
  );
}

function NavItem({
  label,
  path,
  current,
  count = 0,
  depth = 0,
  small = false,
  describe = t.pages.unread,
  alert = false,
}: {
  label: string;
  path: string;
  current: string;
  count?: number;
  depth?: number;
  small?: boolean;
  /** The count for screen readers. */
  describe?: (args: { n: number }) => string;
  alert?: boolean;
}) {
  const base = `flex w-full items-center justify-between gap-2 rounded-md px-3 text-left text-sm ${small ? "py-1" : "py-2"}`;
  const active = path === current;
  return (
    <button
      type="button"
      aria-current={active ? "page" : undefined}
      onClick={() => navigate(path)}
      style={{ paddingLeft: `${0.75 + depth * 0.75}rem` }}
      className={
        active
          ? `${base} bg-brand/10 font-medium text-brand dark:bg-brand/30 dark:text-white`
          : `${base} hover:bg-zinc-200/60 dark:hover:bg-zinc-800`
      }
    >
      <span className="truncate" title={label}>
        {label}
      </span>
      {count > 0 && (
        <span
          aria-label={describe({ n: count })}
          className={`shrink-0 text-xs font-medium tabular-nums ${alert ? errorText : ""}`}
        >
          {count}
        </span>
      )}
    </button>
  );
}
