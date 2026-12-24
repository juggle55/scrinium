import { useLayoutEffect, useRef, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { showDialog } from "./actions";
import { newVersion, saveOfflinePage } from "./install";
import { api, ApiError, type User } from "./api";
import CalendarPage from "./calendar/CalendarPage";
import Compose from "./Compose";
import ContactsPage from "./contacts/ContactsPage";
import { MenuButton } from "./Drawer";
import { folderLabel } from "./folders";
import { language, pickLanguage, setLanguage, t } from "./i18n";
import { useLiveUpdates } from "./live";
import Login from "./Login";
import MessageList from "./MessageList";
import { Drafts, Outbox } from "./Outbox";
import { useRenewDevice, useUnreadBadge } from "./notifications";
import Overlays from "./Overlays";
import { accountsQuery, localeQuery, localesQuery, mailboxesQuery, messagesKey, preferencesQuery } from "./queries";
import { navigate, usePath } from "./router";
import Search, { openSearch } from "./Search";
import { loadUser, meKey } from "./session";
import Settings from "./Settings";
import { useShortcuts } from "./shortcuts";
import Sidebar from "./Sidebar";
import { errorBox, primaryButton } from "./ui";

export default function App() {
  const me = useQuery({ queryKey: meKey, queryFn: loadUser });
  const preferences = useQuery({ ...preferencesQuery, enabled: !!me.data });
  const locales = useQuery(localesQuery);
  const loading = me.isPending || (!!me.data && preferences.isPending);
  const wanted = pickLanguage(preferences.data?.language ?? "", navigator.languages, locales.data ?? []);
  const texts = useQuery({ ...localeQuery(wanted), enabled: !loading && locales.isSuccess });
  // Without the server, there is English.
  const ready = locales.isError || texts.isSuccess || texts.isError;
  const started = useRef(false);
  if (ready) {
    // Everything below is rendered again with this component, in the new
    // language: nothing in between uses memo.
    setLanguage(wanted, navigator.languages);
  }
  useLayoutEffect(() => {
    document.documentElement.lang = language;
    void saveOfflinePage();
  });

  // Another language is loaded while the page stays in the one before.
  if (loading || !(ready || started.current)) {
    return null; // answers within milliseconds, so no loading screen
  }
  started.current = true;
  if (me.data === undefined) {
    return (
      <main className="flex h-full items-center justify-center p-6">
        <p className={errorBox}>
          {t.noServer} {me.error instanceof ApiError && me.error.message}
        </p>
      </main>
    );
  }
  return me.data === null ? <Login /> : <Shell user={me.data} />;
}

function Shell({ user }: { user: User }) {
  useLiveUpdates();
  useRenewDevice();
  useUnreadBadge();
  const path = usePath();
  // "/", "/mailbox/5", and with an open message "/m/7" or "/mailbox/5/m/7"
  const match = /^(\/mailbox\/(\d+))?(?:\/m\/(\d+))?\/?$/.exec(path);
  const listPath = match?.[1] ?? "/";
  const mailboxId = match?.[2] ? Number(match[2]) : undefined;
  const selected = match?.[3] ? Number(match[3]) : undefined;
  const draftId = Number(/^\/compose\/(\d+)$/.exec(path)?.[1]);
  const pages: Record<string, { title: string; page: ReactNode }> = {
    "/settings": { title: t.pages.settings, page: <Settings /> },
    "/drafts": { title: t.pages.drafts, page: <Drafts /> },
    "/outbox": { title: t.pages.outbox, page: <Outbox /> },
  };
  const page = pages[path];
  // "/search", and with an open message "/search/m/7"
  const search = /^\/search(?:\/m\/(\d+))?\/?$/.exec(path);
  const inContacts = /^\/contacts(\/|$)/.test(path);
  const inCalendar = /^\/calendar(\/|$)/.test(path);
  useShortcuts({
    "?": () => showDialog({ kind: "shortcuts" }),
    ...(!search && !inContacts && { "/": () => openSearch(match ? listPath : path, mailboxId) }),
  });

  return (
    <div className="flex h-full">
      <Sidebar user={user} path={inCalendar ? "/calendar" : inContacts ? "/contacts" : page || draftId || search ? path : listPath} location={path} />
      <main className="flex min-w-0 flex-1 flex-col">
        <NewVersion />
        {draftId ? (
          <Compose key={draftId} id={draftId} />
        ) : inCalendar ? (
          <CalendarPage path={path} />
        ) : inContacts ? (
          <ContactsPage path={path} />
        ) : search ? (
          <Search selected={search[1] ? Number(search[1]) : undefined} />
        ) : page ? (
          <>
            <Header title={page.title} />
            <section className="flex-1 overflow-y-auto p-4 md:p-6">
              <div className="mx-auto max-w-2xl">
                {page.page}
              </div>
            </section>
          </>
        ) : mailboxId ? (
          <Folder key={mailboxId} id={mailboxId} path={listPath} selected={selected} />
        ) : (
          <UnifiedInbox selected={selected} />
        )}
      </main>
      <Overlays />
    </div>
  );
}

/** Offers to load the new version. Pages with something unsaved ask before they are left. */
function NewVersion() {
  if (!newVersion.use()) {
    return null;
  }
  return (
    <p role="status" className="flex shrink-0 items-center justify-center gap-3 bg-brand px-4 py-2 text-sm text-white">
      {t.app.newVersion}
      <button type="button" onClick={() => window.location.reload()} className="font-semibold underline">
        {t.app.load}
      </button>
    </p>
  );
}

/** With onSearch, there is a button that looks like a search field. */
function Header({ title, detail, onSearch }: { title: string; detail?: string; onSearch?: () => void }) {
  return (
    <header className="flex h-14 shrink-0 items-center gap-2 border-b border-zinc-200 px-4 text-sm md:px-6 dark:border-zinc-800">
      <MenuButton />
      <h1 className="font-semibold max-md:truncate">{title}</h1>
      {detail && <span className="truncate text-zinc-500 max-md:min-w-14">{detail}</span>}
      {onSearch && (
        <button
          type="button"
          onClick={onSearch}
          aria-keyshortcuts="/"
          className="ml-auto flex w-56 min-w-20 items-center justify-between rounded-md border border-zinc-300 px-3 py-1.5 text-zinc-500 max-md:w-20 max-md:shrink-0 dark:border-zinc-700"
        >
          {t.search}
          <kbd aria-hidden className="font-mono text-xs max-md:hidden">
            /
          </kbd>
        </button>
      )}
    </header>
  );
}

function UnifiedInbox({ selected }: { selected?: number }) {
  const accounts = useQuery(accountsQuery);
  return (
    <>
      <Header title={t.pages.unified} onSearch={() => openSearch("/")} />
      {accounts.data?.length === 0 ? (
        <div className="space-y-4 p-6 text-center">
          <p className="text-sm text-zinc-500">{t.list.addAccount}</p>
          <button type="button" onClick={() => navigate("/settings")} className={primaryButton}>
            {t.openSettings}
          </button>
        </div>
      ) : (
        <MessageList
          queryKey={messagesKey("unified")}
          load={(before, _, grouped) => api.unifiedInbox({ before, grouped, limit: 100 })}
          path="/"
          selected={selected}
          emptyText={t.list.empty}
        />
      )}
    </>
  );
}

function Folder({ id, path, selected }: { id: number; path: string; selected?: number }) {
  const accounts = useQuery(accountsQuery);
  const mailboxes = useQuery(mailboxesQuery);
  const mailbox = mailboxes.data?.find((m) => m.id === id);

  if (mailboxes.data && !mailbox) {
    return (
      <>
        <Header title={t.list.noFolder} />
        <p className="p-6 text-center text-sm text-zinc-500">{t.list.noFolderText}</p>
      </>
    );
  }
  return (
    <>
      <Header
        title={mailbox ? folderLabel(mailbox) : ""}
        detail={accounts.data?.find((a) => a.id === mailbox?.accountId)?.displayName}
        onSearch={() => openSearch(path, id)}
      />
      <MessageList
        queryKey={messagesKey(id)}
        load={(before, _, grouped) => api.listMessages({ mailbox: id, before, grouped, limit: 100 })}
        path={path}
        selected={selected}
        emptyText={t.list.emptyFolder}
      />
    </>
  );
}
