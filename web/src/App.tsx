import { useMutation, useQuery } from "@tanstack/react-query";
import { api, type User } from "./api";
import Login from "./Login";
import { navigate, usePath } from "./router";
import { meKey, setUser } from "./session";
import Settings from "./Settings";
import { errorBox } from "./ui";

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
  const path = usePath();
  const settings = path === "/settings";

  return (
    <div className="flex h-full">
      <Sidebar user={user} settings={settings} />
      <main className="flex min-w-0 flex-1 flex-col">
        <header className="flex h-14 shrink-0 items-center border-b border-zinc-200 px-6 dark:border-zinc-800">
          <h1 className="text-sm font-semibold">{settings ? "Settings" : "Unified inbox"}</h1>
        </header>
        {settings ? (
          <section className="flex-1 overflow-y-auto p-6">
            <div className="mx-auto max-w-2xl">
              <Settings />
            </div>
          </section>
        ) : (
          <section className="flex flex-1 items-center justify-center p-6">
            <div className="max-w-md space-y-6 text-center">
              <div>
                <p className="text-lg font-medium">Your mail will appear here</p>
                <p className="mt-1 text-sm text-zinc-500 dark:text-zinc-400">
                  You can already add your accounts in the settings. Showing their mail comes next.
                </p>
              </div>
              <StatusCard />
            </div>
          </section>
        )}
      </main>
    </div>
  );
}

function Sidebar({ user, settings }: { user: User; settings: boolean }) {
  const accounts = useQuery({ queryKey: ["accounts"], queryFn: api.accounts });
  const logout = useMutation({ mutationFn: api.logout, onSuccess: () => setUser(null) });

  return (
    <aside className="flex w-60 shrink-0 flex-col border-r border-zinc-200 bg-zinc-50 dark:border-zinc-800 dark:bg-zinc-900">
      <div className="flex h-14 items-center gap-2 px-4">
        <img src="/favicon.svg" alt="" className="h-6 w-6" />
        <span className="font-semibold tracking-tight">Scrinium</span>
      </div>
      <nav className="flex-1 space-y-1 overflow-y-auto px-2 py-2">
        <NavItem label="Unified inbox" path="/" active={!settings} />
        <NavItem label="Calendar" />
        <NavItem label="Contacts" />
        <NavItem label="Settings" path="/settings" active={settings} />
        {accounts.data && accounts.data.length > 0 && (
          <ul aria-label="Mail accounts" className="space-y-1 px-3 pt-4 text-sm">
            {accounts.data.map((a) => (
              <li key={a.id} className="flex items-center gap-2">
                <span className="h-2 w-2 shrink-0 rounded-full" style={{ backgroundColor: a.color }} />
                <span className="truncate" title={a.email}>
                  {a.displayName}
                </span>
              </li>
            ))}
          </ul>
        )}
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
    </aside>
  );
}

/** Without a path, the page does not exist yet. */
function NavItem({ label, path, active = false }: { label: string; path?: string; active?: boolean }) {
  const base = "flex w-full items-center rounded-md px-3 py-2 text-left text-sm";
  if (!path) {
    return (
      <button type="button" disabled className={`${base} cursor-not-allowed justify-between text-zinc-400`}>
        {label}
        <span className="text-xs">soon</span>
      </button>
    );
  }
  return (
    <button
      type="button"
      aria-current={active ? "page" : undefined}
      onClick={() => navigate(path)}
      className={
        active
          ? `${base} bg-brand/10 font-medium text-brand dark:bg-brand/30 dark:text-white`
          : `${base} hover:bg-zinc-200/60 dark:hover:bg-zinc-800`
      }
    >
      {label}
    </button>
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
    <p className={errorBox}>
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
