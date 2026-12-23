import { useEffect, useRef, useSyncExternalStore, type ReactNode } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api, type Account, type Mailbox, type User } from "./api";
import CalendarList from "./calendar/CalendarList";
import { sortFolders } from "./folders";
import { draftsKey, mailboxesKey, outboxKey, statusKey } from "./live";
import { compose } from "./drafts";
import { navigate } from "./router";
import { setUser } from "./session";
import { useShortcuts } from "./shortcuts";
import { primaryButton } from "./ui";

type Props = {
  user: User;
  /** The entry to highlight. */
  path: string;
  /** The page that is really open, which may be a message in that entry. */
  location: string;
};

/** Next to the page in wide windows, otherwise in a drawer. */
export default function Sidebar({ user, path, location }: Props) {
  const accounts = useQuery({ queryKey: ["accounts"], queryFn: api.accounts });
  const mailboxes = useQuery({ queryKey: mailboxesKey, queryFn: api.mailboxes });
  const logout = useMutation({ mutationFn: api.logout, onSuccess: () => setUser(null) });

  const drafts = useQuery({ queryKey: draftsKey, queryFn: api.drafts });
  const outbox = useQuery({ queryKey: outboxKey, queryFn: api.outbox });
  const write = useMutation({ mutationFn: compose });
  // Send from the account whose folder is open, otherwise from the first one.
  const openBox = mailboxes.data?.find((m) => path === `/mailbox/${m.id}`);
  const sender = openBox?.accountId ?? accounts.data?.find((a) => a.enabled)?.id ?? accounts.data?.[0]?.id;
  const writeNew = () => {
    if (sender !== undefined && !write.isPending && !window.location.pathname.startsWith("/compose/")) {
      write.mutate({ mode: "new", accountId: sender });
    }
  };
  useShortcuts({ c: writeNew });
  const stuck = outbox.data?.some((m) => m.state === "failed" || m.state === "unclear");

  const enabled = new Set(accounts.data?.filter((a) => a.enabled).map((a) => a.id));
  const unread = (mailboxes.data ?? [])
    .filter((m) => m.role === "inbox" && enabled.has(m.accountId))
    .reduce((sum, m) => sum + m.unread, 0);

  const open = useSyncExternalStore(subscribe, () => drawerOpen);
  useEffect(() => () => setDrawer(false), []); // after logging out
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
            {write.isError ? "That failed, try again" : "New message"}
          </button>
        </div>
      )}
      <nav className="flex-1 space-y-1 overflow-y-auto px-2 py-2">
        <NavItem label="Unified inbox" path="/" current={path} count={unread} />
        <NavItem label="Drafts" path="/drafts" current={path} count={drafts.data?.length} countLabel="drafts" />
        <NavItem
          label="Outbox"
          path="/outbox"
          current={path}
          count={outbox.data?.length}
          countLabel={stuck ? "messages, some need your attention" : "messages waiting"}
          alert={stuck}
        />
        <NavItem label="Calendar" path="/calendar" current={path} />
        <NavItem label="Contacts" current={path} />
        <NavItem label="Settings" path="/settings" current={path} />
        {path === "/calendar" && <CalendarList />}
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
          No accounts connected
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
          {logout.isError ? "Log out failed, retry" : "Log out"}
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

// --- the drawer --------------------------------------------------------------

/** Where Tailwind's "md" begins and the sidebar has its place next to the page. */
const wide = "(width >= 48rem)";

// Every page has its own header with the button, so the state lives here.
let drawerOpen = false;
const listeners = new Set<() => void>();

function setDrawer(open: boolean) {
  drawerOpen = open;
  listeners.forEach((listener) => listener());
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

/** Opens the sidebar in narrow windows. Belongs at the start of each header. */
export function MenuButton() {
  const open = useSyncExternalStore(subscribe, () => drawerOpen);
  return (
    <button
      type="button"
      data-menu
      aria-label="Menu"
      aria-haspopup="dialog"
      aria-expanded={open}
      onClick={() => setDrawer(true)}
      className="-ml-2 shrink-0 rounded-md p-2 hover:bg-zinc-100 md:hidden dark:hover:bg-zinc-800"
    >
      <svg
        aria-hidden
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
        className="h-5 w-5"
      >
        <path d="M4 6h16M4 12h16M4 18h16" />
      </svg>
    </button>
  );
}

/** A modal dialog, so the browser keeps the focus inside and handles Escape. */
function Drawer({ location, children }: { location: string; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  const openedAt = useRef(location);

  useEffect(() => {
    const dialog = ref.current!;
    dialog.showModal();
    const query = window.matchMedia(wide);
    const close = () => query.matches && setDrawer(false);
    close();
    query.addEventListener("change", close);
    return () => {
      query.removeEventListener("change", close);
      dialog.close();
      // The button that had the focus is gone if another page was opened.
      if (!document.activeElement || document.activeElement === document.body) {
        document.querySelector<HTMLElement>("[data-menu]")?.focus();
      }
    };
  }, []);
  useEffect(() => {
    if (location !== openedAt.current) {
      setDrawer(false);
    }
  }, [location]);

  return (
    <dialog
      ref={ref}
      aria-label="Menu"
      onCancel={(e) => {
        e.preventDefault(); // React removes it
        setDrawer(false);
      }}
      // Some browsers do not ask before they close it.
      onClose={() => !ref.current?.open && setDrawer(false)}
      onClick={(e) => {
        const target = e.target as HTMLElement;
        // Outside, or on the page that is already open.
        if (target === ref.current || target.closest("[aria-current=page]")) {
          setDrawer(false);
        }
      }}
      className="m-0 h-full max-h-none w-72 max-w-[85vw] bg-zinc-50 p-0 text-zinc-900 shadow-xl backdrop:bg-black/40 dark:bg-zinc-900 dark:text-zinc-100"
    >
      <div className="flex h-full flex-col">{children}</div>
    </dialog>
  );
}

function AccountFolders({ account, mailboxes, path }: { account: Account; mailboxes: Mailbox[]; path: string }) {
  const status = useQuery({ queryKey: statusKey(account.id), queryFn: () => api.accountStatus(account.id) }).data;

  return (
    <section aria-label={account.displayName} className="pt-4">
      <h2 className="flex items-center gap-2 px-3 pb-1 text-xs font-medium text-zinc-500">
        <span className="h-2 w-2 shrink-0 rounded-full" style={{ backgroundColor: account.color }} />
        <span className="min-w-0 flex-1 truncate" title={account.email}>
          {account.displayName}
        </span>
        {status?.state === "syncing" && <span>syncing…</span>}
        {status?.state === "paused" && <span>paused</span>}
      </h2>
      {status && (status.state === "stopped" || status.state === "retrying") && (
        <button
          type="button"
          onClick={() => navigate("/settings")}
          className="block w-full rounded-md px-3 py-1 text-left text-xs text-red-700 hover:underline dark:text-red-300"
        >
          {status.lastError}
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

/** Without a path, the page does not exist yet. */
function NavItem({
  label,
  path,
  current,
  count = 0,
  depth = 0,
  small = false,
  countLabel = "unread",
  alert = false,
}: {
  label: string;
  path?: string;
  current: string;
  count?: number;
  depth?: number;
  small?: boolean;
  countLabel?: string;
  alert?: boolean;
}) {
  const base = `flex w-full items-center justify-between gap-2 rounded-md px-3 text-left text-sm ${small ? "py-1" : "py-2"}`;
  if (!path) {
    return (
      <button type="button" disabled className={`${base} cursor-not-allowed text-zinc-400`}>
        {label}
        <span className="text-xs">soon</span>
      </button>
    );
  }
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
          aria-label={`${count} ${countLabel}`}
          className={`shrink-0 text-xs font-medium tabular-nums ${alert ? "text-red-700 dark:text-red-300" : ""}`}
        >
          {count}
        </span>
      )}
    </button>
  );
}
