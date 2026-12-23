import { useEffect, useRef, useState, type ReactNode } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { act, closeDialog, closeNotice, useActionState, type Notice, type Target } from "./actions";
import { api } from "./api";
import { sortFolders } from "./folders";
import { mailboxesKey } from "./live";
import { calendarShortcuts, shortcuts } from "./shortcuts";
import { errorBox, field, primaryButton, secondaryButton } from "./ui";

const noticeTime = 8000;

/** Dialogs and notices, on top of every page. */
export default function Overlays() {
  const { dialogs, notice } = useActionState();
  const dialog = dialogs[0];
  return (
    <>
      <div role="status" className="pointer-events-none fixed inset-x-0 bottom-6 z-20 flex justify-center px-4">
        {notice && <NoticeBox key={notice.key} notice={notice} />}
      </div>
      {dialog?.kind === "move" && <Move messages={dialog.messages} onDone={dialog.onDone} />}
      {dialog?.kind === "archive" && <PickArchive messages={dialog.messages} />}
      {dialog?.kind === "confirm" && (
        <Modal title={dialog.title}>
          <p className="text-sm">{dialog.text}</p>
          <Buttons>
            <button
              type="button"
              autoFocus
              className={primaryButton}
              onClick={() => {
                closeDialog();
                dialog.run();
              }}
            >
              {dialog.button}
            </button>
          </Buttons>
        </Modal>
      )}
      {dialog?.kind === "shortcuts" && (
        <Modal title="Keyboard shortcuts">
          <ShortcutList list={shortcuts} />
          <p className="text-xs text-zinc-500">
            With messages selected, e, #, u and s apply to all of them. After a click into a formatted message, click
            outside of it first.
          </p>
          <h3 className="text-sm font-semibold">In the calendar</h3>
          <ShortcutList list={calendarShortcuts} />
          <Buttons close="Close" />
        </Modal>
      )}
    </>
  );
}

function ShortcutList({ list }: { list: [keys: string, what: string][] }) {
  return (
    <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5 text-sm">
      {list.map(([keys, what]) => (
        <div key={keys} className="contents">
          <dt>
            <kbd className="rounded border border-zinc-300 px-1.5 py-0.5 font-mono text-xs dark:border-zinc-700">
              {keys}
            </kbd>
          </dt>
          <dd>{what}</dd>
        </div>
      ))}
    </dl>
  );
}

function NoticeBox({ notice }: { notice: Notice }) {
  const [held, setHeld] = useState(false); // while the mouse or the focus is on it
  useEffect(() => {
    if (!held) {
      const timer = window.setTimeout(closeNotice, noticeTime);
      return () => window.clearTimeout(timer);
    }
  }, [held]);
  return (
    <div
      onMouseEnter={() => setHeld(true)}
      onMouseLeave={() => setHeld(false)}
      onFocus={() => setHeld(true)}
      onBlur={() => setHeld(false)}
      className={`pointer-events-auto flex max-w-xl items-center gap-4 rounded-md px-4 py-3 text-sm text-white shadow-lg ${
        notice.failed ? "bg-red-800" : "bg-zinc-800 dark:bg-zinc-700"
      }`}
    >
      <span className="min-w-0 break-words">{notice.text}</span>
      {notice.undo && (
        <button type="button" onClick={notice.undo} className="shrink-0 font-semibold text-brand-accent">
          Undo
        </button>
      )}
      <button type="button" aria-label="Close" onClick={closeNotice} className="shrink-0">
        ×
      </button>
    </div>
  );
}

function Modal({ title, children }: { title: string; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    if (!ref.current?.open) {
      ref.current?.showModal();
    }
  }, []);
  return (
    <dialog
      ref={ref}
      aria-label={title}
      onCancel={(e) => {
        e.preventDefault(); // React removes it
        closeDialog();
      }}
      onClick={(e) => e.target === ref.current && closeDialog()}
      className="m-auto w-full max-w-[min(28rem,calc(100%-2rem))] rounded-lg bg-white p-0 text-zinc-900 shadow-xl backdrop:bg-black/40 dark:bg-zinc-900 dark:text-zinc-100"
    >
      <div className="space-y-4 p-5">
        <h2 className="font-semibold">{title}</h2>
        {children}
      </div>
    </dialog>
  );
}

function Buttons({ close = "Cancel", children }: { close?: string; children?: ReactNode }) {
  return (
    <div className="flex justify-end gap-2">
      <button type="button" onClick={closeDialog} className={secondaryButton}>
        {close}
      </button>
      {children}
    </div>
  );
}

type FoldersProps = {
  messages: Target[];
  /** Leaves out the trash and others with a purpose. */
  ordinary?: boolean;
  disabled?: boolean;
  onPick: (id: number) => void;
};

/** The folders of the account the messages are in, except their own. */
function Folders({ messages, ordinary, disabled, onPick }: FoldersProps) {
  const mailboxes = useQuery({ queryKey: mailboxesKey, queryFn: api.mailboxes });
  const [filter, setFilter] = useState("");
  const { accountId, mailboxId } = messages[0];
  const folders = sortFolders(
    mailboxes.data?.filter((b) => b.accountId === accountId && b.id !== mailboxId && !(ordinary && b.role)) ?? [],
  ).filter((f) => matches(f.label, f.mailbox.name, filter));
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        if (filter && folders.length > 0 && !disabled) {
          onPick(folders[0].mailbox.id);
        }
      }}
    >
      <input
        aria-label="Find a folder"
        placeholder="Find a folder"
        autoFocus
        className={field}
        value={filter}
        onChange={(e) => setFilter(e.target.value)}
      />
      <ul className="mt-2 max-h-64 overflow-y-auto">
        {folders.map(({ mailbox, label, depth }) => (
          <li key={mailbox.id}>
            <button
              type="button"
              disabled={disabled}
              onClick={() => onPick(mailbox.id)}
              style={{ paddingLeft: `${0.75 + depth * 0.75}rem` }}
              className="w-full truncate rounded-md py-1.5 pr-3 text-left text-sm hover:bg-zinc-100 dark:hover:bg-zinc-800"
            >
              {label}
            </button>
          </li>
        ))}
        {folders.length === 0 && <li className="px-3 py-1.5 text-sm text-zinc-500">No other folder.</li>}
      </ul>
    </form>
  );
}

function matches(label: string, name: string, filter: string): boolean {
  const text = filter.trim().toLowerCase();
  return label.toLowerCase().includes(text) || name.toLowerCase().includes(text);
}

function Move({ messages, onDone }: { messages: Target[]; onDone: () => void }) {
  return (
    <Modal title={messages.length === 1 ? "Move the message to" : `Move ${messages.length} messages to`}>
      <Folders
        messages={messages}
        onPick={(mailboxId) => {
          closeDialog();
          onDone();
          void act(messages, "move", { mailboxId });
        }}
      />
      <Buttons />
    </Modal>
  );
}

function PickArchive({ messages }: { messages: Target[] }) {
  const accounts = useQuery({ queryKey: ["accounts"], queryFn: api.accounts });
  const { accountId } = messages[0];
  const account = accounts.data?.find((a) => a.id === accountId);
  const pick = useMutation({
    mutationFn: (mailboxId?: number) => api.setArchive(accountId, mailboxId),
    onSuccess: () => {
      closeDialog();
      void act(messages, "archive");
    },
  });
  return (
    <Modal title="Where should archived messages go?">
      <p className="text-sm">
        {account?.displayName ?? "This account"} has no archive folder. Scrinium will remember your choice.
      </p>
      <Folders ordinary messages={messages} disabled={pick.isPending} onPick={(id) => pick.mutate(id)} />
      {pick.isError && (
        <p role="alert" className={errorBox}>
          {pick.error.message}
        </p>
      )}
      <Buttons>
        <button type="button" disabled={pick.isPending} onClick={() => pick.mutate(undefined)} className={primaryButton}>
          Create “Archive”
        </button>
      </Buttons>
    </Modal>
  );
}
