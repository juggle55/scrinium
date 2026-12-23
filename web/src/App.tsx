import type { ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { api, type User } from "./api";
import { folderLabel } from "./folders";
import { mailboxesKey, useLiveUpdates } from "./live";
import Compose from "./Compose";
import Login from "./Login";
import MessageList from "./MessageList";
import { Drafts, Outbox } from "./Outbox";
import Overlays from "./Overlays";
import { navigate, usePath } from "./router";
import { meKey } from "./session";
import Settings from "./Settings";
import Sidebar from "./Sidebar";
import { showDialog } from "./actions";
import { useShortcuts } from "./shortcuts";
import { errorBox, primaryButton } from "./ui";

export default function App() {
  const me = useQuery({ queryKey: meKey, queryFn: api.me });

  if (me.isPending) {
    return null; // answers within milliseconds, so no loading screen
  }
  if (me.data === undefined) {
    return (
      <main className="flex h-full items-center justify-center p-6">
        <p className={errorBox}>Can't reach the Scrinium server: {me.error?.message}</p>
      </main>
    );
  }
  return me.data === null ? <Login /> : <Shell user={me.data} />;
}

function Shell({ user }: { user: User }) {
  useLiveUpdates();
  useShortcuts({ "?": () => showDialog({ kind: "shortcuts" }) });
  const path = usePath();
  // "/", "/mailbox/5", and with an open message "/m/7" or "/mailbox/5/m/7"
  const match = /^(\/mailbox\/(\d+))?(?:\/m\/(\d+))?\/?$/.exec(path);
  const listPath = match?.[1] ?? "/";
  const mailboxId = match?.[2] ? Number(match[2]) : undefined;
  const selected = match?.[3] ? Number(match[3]) : undefined;
  const draftId = Number(/^\/compose\/(\d+)$/.exec(path)?.[1]);
  const pages: Record<string, { title: string; page: ReactNode }> = {
    "/settings": { title: "Settings", page: <Settings /> },
    "/drafts": { title: "Drafts", page: <Drafts /> },
    "/outbox": { title: "Outbox", page: <Outbox /> },
  };
  const page = pages[path];

  return (
    <div className="flex h-full">
      <Sidebar user={user} path={page || draftId ? path : listPath} />
      <main className="flex min-w-0 flex-1 flex-col">
        {draftId ? (
          <Compose key={draftId} id={draftId} />
        ) : page ? (
          <>
            <Header title={page.title} />
            <section className="flex-1 overflow-y-auto p-6">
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

function Header({ title, detail }: { title: string; detail?: string }) {
  return (
    <header className="flex h-14 shrink-0 items-center gap-2 border-b border-zinc-200 px-6 text-sm dark:border-zinc-800">
      <h1 className="font-semibold">{title}</h1>
      {detail && <span className="truncate text-zinc-500">{detail}</span>}
    </header>
  );
}

function UnifiedInbox({ selected }: { selected?: number }) {
  const accounts = useQuery({ queryKey: ["accounts"], queryFn: api.accounts });
  return (
    <>
      <Header title="Unified inbox" />
      {accounts.data?.length === 0 ? (
        <div className="space-y-4 p-6 text-center">
          <p className="text-sm text-zinc-500">Add a mail account to see your messages here.</p>
          <button type="button" onClick={() => navigate("/settings")} className={primaryButton}>
            Open settings
          </button>
        </div>
      ) : (
        <MessageList mailbox="unified" path="/" selected={selected} emptyText="No messages." />
      )}
    </>
  );
}

function Folder({ id, path, selected }: { id: number; path: string; selected?: number }) {
  const accounts = useQuery({ queryKey: ["accounts"], queryFn: api.accounts });
  const mailboxes = useQuery({ queryKey: mailboxesKey, queryFn: api.mailboxes });
  const mailbox = mailboxes.data?.find((m) => m.id === id);

  if (mailboxes.data && !mailbox) {
    return (
      <>
        <Header title="Folder not found" />
        <p className="p-6 text-center text-sm text-zinc-500">
          This folder does not exist any more. It may have been renamed or deleted.
        </p>
      </>
    );
  }
  return (
    <>
      <Header
        title={mailbox ? folderLabel(mailbox) : ""}
        detail={accounts.data?.find((a) => a.id === mailbox?.accountId)?.displayName}
      />
      <MessageList mailbox={id} path={path} selected={selected} emptyText="No messages in this folder." />
    </>
  );
}
