import { useMutation, useQuery } from "@tanstack/react-query";
import { api, type User } from "./api";
import Login from "./Login";
import { meKey, setUser } from "./session";

type NavItem = { label: string; ready: boolean };

const nav: NavItem[] = [
  { label: "Unified inbox", ready: true },
  { label: "Calendar", ready: false },
  { label: "Contacts", ready: false },
];

export default function App() {
  const me = useQuery({ queryKey: meKey, queryFn: api.me });

  if (me.isPending) {
    return null; // answers within milliseconds, so no loading screen
  }
  if (me.data === undefined) {
    return (
      <main className="flex h-full items-center justify-center p-6">
        <ServerError error={me.error} />
      </main>
    );
  }
  return me.data === null ? <Login /> : <Shell user={me.data} />;
}

function Shell({ user }: { user: User }) {
  return (
    <div className="flex h-full">
      <Sidebar user={user} />
      <main className="flex flex-1 flex-col">
        <header className="flex h-14 items-center border-b border-zinc-200 px-6 dark:border-zinc-800">
          <h1 className="text-sm font-semibold">Unified inbox</h1>
        </header>
        <section className="flex flex-1 items-center justify-center p-6">
          <div className="max-w-md space-y-6 text-center">
            <div>
              <p className="text-lg font-medium">Your mail will appear here</p>
              <p className="mt-1 text-sm text-zinc-500 dark:text-zinc-400">
                Connecting IMAP accounts arrives in milestone M1. Every account's
                inbox will show up in this one list.
              </p>
            </div>
            <StatusCard />
          </div>
        </section>
      </main>
    </div>
  );
}

function Sidebar({ user }: { user: User }) {
  const logout = useMutation({ mutationFn: api.logout, onSuccess: () => setUser(null) });

  return (
    <aside className="flex w-60 shrink-0 flex-col border-r border-zinc-200 bg-zinc-50 dark:border-zinc-800 dark:bg-zinc-900">
      <div className="flex h-14 items-center gap-2 px-4">
        <img src="/favicon.svg" alt="" className="h-6 w-6" />
        <span className="font-semibold tracking-tight">Scrinium</span>
      </div>
      <nav className="flex-1 space-y-1 px-2 py-2">
        {nav.map((item) => (
          <button
            key={item.label}
            type="button"
            disabled={!item.ready}
            className={
              item.ready
                ? "flex w-full items-center rounded-md bg-brand/10 px-3 py-2 text-left text-sm font-medium text-brand dark:bg-brand/30 dark:text-white"
                : "flex w-full cursor-not-allowed items-center justify-between rounded-md px-3 py-2 text-left text-sm text-zinc-400"
            }
          >
            {item.label}
            {!item.ready && <span className="text-xs">soon</span>}
          </button>
        ))}
      </nav>
      <div className="border-t border-zinc-200 px-4 py-3 text-xs text-zinc-500 dark:border-zinc-800">
        No accounts connected
      </div>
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
    </aside>
  );
}

function StatusCard() {
  const status = useQuery({ queryKey: ["status"], queryFn: api.status });

  if (status.isPending) {
    return <p className="text-sm text-zinc-500">Checking server…</p>;
  }
  if (status.isError) {
    return <ServerError error={status.error} />;
  }

  const { version, schemaVersion, accounts } = status.data;
  return (
    <dl className="grid grid-cols-3 gap-px overflow-hidden rounded-lg border border-zinc-200 bg-zinc-200 text-sm dark:border-zinc-800 dark:bg-zinc-800">
      <Stat label="Version" value={version} />
      <Stat label="Schema" value={`v${schemaVersion}`} />
      <Stat label="Accounts" value={String(accounts)} />
    </dl>
  );
}

function ServerError({ error }: { error: Error | null }) {
  return (
    <p className="rounded-md border border-red-300 bg-red-50 px-4 py-3 text-sm text-red-800 dark:border-red-900 dark:bg-red-950 dark:text-red-200">
      Can't reach the Scrinium server: {error?.message}
    </p>
  );
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="bg-white px-3 py-2 dark:bg-zinc-950">
      <dt className="text-xs text-zinc-500">{label}</dt>
      <dd className="font-mono">{value}</dd>
    </div>
  );
}
