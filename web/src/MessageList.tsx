import { useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { useInfiniteQuery, useQuery, type keepPreviousData } from "@tanstack/react-query";
import { useVirtualizer } from "@tanstack/react-virtual";
import { act, applyPending, remove, showDialog, useActionState, type Target } from "./actions";
import { api, isBadRequest, type Account, type Mailbox, type Message, type MessagePage } from "./api";
import { folderLabel } from "./folders";
import { mailboxesKey } from "./live";
import MessageView from "./MessageView";
import { navigate } from "./router";
import { useShortcuts } from "./shortcuts";
import { errorBox, secondaryButton } from "./ui";

const rowHeight = 60;

type Props = {
  /** Names what is listed. It has to begin with "messages". */
  queryKey: readonly unknown[];
  load: (before: string, signal: AbortSignal) => Promise<MessagePage>;
  /** What to show until a new queryKey is loaded. */
  placeholder?: typeof keepPreviousData;
  /** Path of this list. An open message adds /m/{id}. */
  path: string;
  /** The open message. */
  selected?: number;
  emptyText: string;
  /** Where Escape leads when there is nothing else to close. */
  onLeave?: () => void;
  /** Say where each message is. */
  showFolders?: boolean;
  /** Messages that appear further up do not move what the user is looking at. */
  keepInPlace?: boolean;
};

/**
 * The messages of a mailbox, of all inboxes or of a search, with the open one
 * next to them. Narrow windows show one or the other. Remount it to switch to
 * another mailbox.
 */
export default function MessageList({
  queryKey,
  load,
  placeholder,
  path,
  selected,
  emptyText,
  onLeave,
  showFolders = false,
  keepInPlace = false,
}: Props) {
  const accounts = useQuery({ queryKey: ["accounts"], queryFn: api.accounts });
  const query = useInfiniteQuery({
    queryKey,
    queryFn: ({ pageParam, signal }) => load(pageParam, signal),
    placeholderData: placeholder,
    initialPageParam: "",
    getNextPageParam: (last) => last.nextCursor || undefined,
  });
  const listed = JSON.stringify(queryKey);
  const { pending } = useActionState();
  const messages = useMemo(
    () => applyPending(query.data?.pages.flatMap((p) => p.messages) ?? [], pending),
    [query.data, pending],
  );

  const scroller = useRef<HTMLDivElement>(null);
  const virtualizer = useVirtualizer({
    count: messages.length,
    getScrollElement: () => scroller.current,
    estimateSize: () => rowHeight,
    getItemKey: (index) => messages[index].id,
    overscan: 10,
  });
  const rows = virtualizer.getVirtualItems();

  // The top of the list is the exception: new messages simply appear there, as
  // long as none is open.
  const top = useRef<{ list: string; id: number; offset: number }>(undefined);
  useLayoutEffect(() => {
    const before = top.current;
    const index = before?.list === listed ? messages.findIndex((m) => m.id === before.id) : -1;
    if (keepInPlace && scroller.current && before && index >= 0 && (before.offset > 0 || selected !== undefined)) {
      const wanted = index * rowHeight + (before.offset % rowHeight);
      if (wanted !== before.offset) {
        // The list may have been too short to scroll there.
        scroller.current.scrollTop = wanted;
      }
    }
    remember();
  }, [messages]);
  function remember() {
    const offset = scroller.current?.scrollTop ?? 0;
    const first = messages[Math.floor(offset / rowHeight)];
    top.current = first && { list: listed, id: first.id, offset };
  }

  // Load the next page before the end comes into view.
  const { hasNextPage, isFetching, isFetchNextPageError, fetchNextPage } = query;
  const nearEnd = rows.length > 0 && rows[rows.length - 1].index >= messages.length - 20;
  useEffect(() => {
    if (nearEnd && hasNextPage && !isFetching && !isFetchNextPageError) {
      void fetchNextPage();
    }
  }, [nearEnd, hasNextPage, isFetching, isFetchNextPageError, fetchNextPage]);

  function open(id: number) {
    // Only the first message is a step in the history, so that going back
    // leads to the list and not through everything that was read.
    navigate(`${path === "/" ? "" : path}/m/${id}`, { replace: selected !== undefined, state: window.history.state });
  }
  const close = (replace = false) => navigate(path, { replace, state: window.history.state });

  const mailboxes = useQuery({ queryKey: mailboxesKey, queryFn: api.mailboxes });
  const [checked, setChecked] = useState<ReadonlySet<number>>(new Set());
  const lastChecked = useRef<number>(undefined);
  const chosen = messages.filter((m) => checked.has(m.id));
  useEffect(() => {
    setChecked(new Set());
    scroller.current?.scrollTo(0, 0);
  }, [listed]);

  /** With range, everything since the last change gets the same state. */
  function check(id: number, range = false) {
    const next = new Set(chosen.map((m) => m.id)); // forgets what is gone
    const value = !next.has(id);
    const index = messages.findIndex((m) => m.id === id);
    const from = range ? messages.findIndex((m) => m.id === lastChecked.current) : -1;
    const [first, last] = from < 0 ? [index, index] : [Math.min(from, index), Math.max(from, index)];
    for (const m of messages.slice(first, last + 1)) {
      if (value) {
        next.add(m.id);
      } else {
        next.delete(m.id);
      }
    }
    lastChecked.current = id;
    setChecked(next);
  }

  // A message opened by its address may not be in the loaded part of the list.
  const opened = useQuery({
    queryKey: ["message", selected],
    queryFn: () => api.message(selected!),
    enabled: false, // MessageView loads it
    gcTime: 0,
  }).data;
  const current: Target | undefined =
    messages.find((m) => m.id === selected) ?? (opened && { ...opened, seen: true, flagged: false });

  /** What a shortcut applies to: the selection, the open or the focused message. */
  function targets(): Target[] {
    if (chosen.length > 0) {
      return chosen;
    }
    if (selected !== undefined) {
      return current ? [current] : [];
    }
    return messages.filter((m) => m.id === focusedId());
  }

  /** After messages went away, the next one opens instead of the open one. */
  function leave(gone: Target[]) {
    setChecked(new Set());
    if (selected === undefined || !gone.some((m) => m.id === selected)) {
      return;
    }
    const stays = (m: Message) => !gone.some((g) => g.id === m.id);
    const index = messages.findIndex((m) => m.id === selected);
    const next = index < 0 ? undefined : (messages.slice(index).find(stays) ?? messages.slice(0, index).reverse().find(stays));
    if (next) {
      open(next.id);
    } else {
      close(true);
    }
  }

  const does = {
    archive: (list: Target[]) => {
      if (list.some((m) => mailboxes.data?.find((b) => b.id === m.mailboxId)?.role !== "archive")) {
        leave(list);
        void act(list, "archive");
      }
    },
    remove: (list: Target[]) => remove(list, () => leave(list)),
    move: (list: Target[]) => {
      if (list.length > 0 && sameAccount(list)) {
        showDialog({ kind: "move", messages: list, onDone: () => leave(list) });
      }
    },
    toggleSeen: (list: Target[]) => void act(list, list.some((m) => !m.seen) ? "seen" : "unseen"),
    toggleFlag: (list: Target[]) => void act(list, list.some((m) => !m.flagged) ? "flag" : "unflag"),
  };

  function step(by: number) {
    const index = messages.findIndex((m) => m.id === selected);
    const next = index < 0 ? 0 : index + by;
    if (next >= 0 && next < messages.length) {
      open(messages[next].id);
      virtualizer.scrollToIndex(next);
    }
  }
  useShortcuts({
    j: () => step(1),
    k: () => step(-1),
    Escape: () => (chosen.length > 0 ? setChecked(new Set()) : selected !== undefined ? close() : onLeave?.()),
    x: () => {
      const id = selected ?? focusedId();
      if (id !== undefined && messages.some((m) => m.id === id)) {
        check(id);
      }
    },
    e: () => does.archive(targets()),
    "#": () => does.remove(targets()),
    u: () => does.toggleSeen(targets()),
    s: () => does.toggleFlag(targets()),
  });

  if (query.isPending) {
    return null;
  }
  if (!query.data) {
    if (isBadRequest(query.error)) {
      return <p className="p-6 text-center text-sm text-zinc-500">{query.error?.message}</p>;
    }
    return <p className={`m-6 ${errorBox}`}>Can't load the messages: {query.error?.message}</p>;
  }
  if (messages.length === 0 && selected === undefined) {
    return <p className="p-6 text-center text-sm text-zinc-500">{emptyText}</p>;
  }
  return (
    <div className="flex min-h-0 flex-1">
      <div
        className={`min-h-0 w-full flex-col border-zinc-200 lg:flex lg:w-80 lg:shrink-0 lg:border-r xl:w-96 dark:border-zinc-800 ${
          selected === undefined ? "flex" : "hidden"
        }`}
      >
        <div className="flex h-11 shrink-0 items-center gap-1 border-b border-zinc-200 pr-2 pl-4 text-sm dark:border-zinc-800">
          <label className="flex min-w-0 flex-1 items-center gap-3 text-zinc-500">
            <input
              type="checkbox"
              checked={chosen.length > 0 && chosen.length === messages.length}
              ref={(box) => {
                if (box) {
                  box.indeterminate = chosen.length > 0 && chosen.length < messages.length;
                }
              }}
              onChange={() => setChecked(new Set(chosen.length > 0 ? [] : messages.map((m) => m.id)))}
            />
            <span className="truncate">
              {chosen.length > 0 ? `${chosen.length} selected` : hasNextPage ? "Select all loaded" : "Select all"}
            </span>
          </label>
          {chosen.length > 0 && (
            <div role="toolbar" aria-label="Selected messages" className="flex shrink-0">
              <IconButton label="Archive (e)" icon="archive" onClick={() => does.archive(chosen)} />
              <IconButton label="Delete (#)" icon="trash" onClick={() => does.remove(chosen)} />
              <IconButton
                label={sameAccount(chosen) ? "Move" : "Move (only within one account)"}
                icon="folder"
                disabled={!sameAccount(chosen)}
                onClick={() => does.move(chosen)}
              />
              <IconButton
                label={chosen.some((m) => !m.seen) ? "Mark as read (u)" : "Mark as unread (u)"}
                icon="mail"
                onClick={() => does.toggleSeen(chosen)}
              />
              <IconButton
                label={chosen.some((m) => !m.flagged) ? "Flag (s)" : "Unflag (s)"}
                icon="star"
                onClick={() => does.toggleFlag(chosen)}
              />
            </div>
          )}
        </div>
        <div ref={scroller} onScroll={remember} tabIndex={0} aria-label="Messages" role="region" className="min-h-0 flex-1 overflow-y-auto">
        <ul className="relative" style={{ height: virtualizer.getTotalSize() }}>
          {rows.map((row) => (
            <li
              key={row.key}
              data-message={messages[row.index].id}
              aria-posinset={row.index + 1}
              aria-setsize={hasNextPage ? -1 : messages.length}
              className="absolute inset-x-0 top-0"
              style={{ height: rowHeight, transform: `translateY(${row.start}px)` }}
            >
              <Row
                message={messages[row.index]}
                folder={showFolders ? mailboxes.data?.find((b) => b.id === messages[row.index].mailboxId) : undefined}
                account={accounts.data?.find((a) => a.id === messages[row.index].accountId)}
                selected={messages[row.index].id === selected}
                checked={checked.has(messages[row.index].id)}
                onOpen={() => open(messages[row.index].id)}
                onCheck={(range) => check(messages[row.index].id, range)}
              />
            </li>
          ))}
        </ul>
        {isFetchNextPageError && (
          <p className="p-4 text-center text-sm">
            Can't load older messages.{" "}
            <button type="button" onClick={() => fetchNextPage()} className={secondaryButton}>
              Retry
            </button>
          </p>
        )}
        </div>
      </div>
      {selected !== undefined ? (
        <MessageView
          key={selected}
          id={selected}
          onClose={() => close()}
          actions={
            current && (
              <>
                <TextButton onClick={() => does.archive([current])}>Archive</TextButton>
                <TextButton onClick={() => does.remove([current])}>Delete</TextButton>
                <TextButton onClick={() => does.move([current])}>Move</TextButton>
                <TextButton onClick={() => does.toggleSeen([current])}>
                  {current.seen ? "Mark unread" : "Mark read"}
                </TextButton>
                <TextButton onClick={() => does.toggleFlag([current])}>{current.flagged ? "Unflag" : "Flag"}</TextButton>
              </>
            )
          }
        />
      ) : (
        <p className="hidden flex-1 items-center justify-center p-6 text-sm text-zinc-500 lg:flex">
          Select a message, or press j to open the first one.
        </p>
      )}
    </div>
  );
}

const sameAccount = (list: Target[]) => list.every((m) => m.accountId === list[0].accountId);

function focusedId(): number | undefined {
  const row = document.activeElement?.closest<HTMLElement>("[data-message]");
  return row ? Number(row.dataset.message) : undefined;
}

function TextButton({ onClick, children }: { onClick: () => void; children: ReactNode }) {
  return (
    <button type="button" onClick={onClick} className={`${secondaryButton} !py-1`}>
      {children}
    </button>
  );
}

const icons = {
  archive: "M3 4h18v4H3zM5 8v12h14V8M10 12h4",
  trash: "M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v5M14 11v5",
  folder: "M3 19V5h6l2 3h10v11zM9 13.5h6M13 11l2.5 2.5L13 16",
  mail: "M3 6h18v12H3zM3 7l9 7 9-7",
  star: "m12 3.5 2.6 5.6 6.1.7-4.5 4.2 1.2 6-5.4-3-5.4 3 1.2-6L3.3 9.8l6.1-.7z",
};

function IconButton({
  label,
  icon,
  disabled,
  onClick,
}: {
  label: string;
  icon: keyof typeof icons;
  disabled?: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      disabled={disabled}
      onClick={onClick}
      className="rounded-md p-2 hover:bg-zinc-100 disabled:opacity-40 dark:hover:bg-zinc-800"
    >
      <svg
        aria-hidden
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
        className="h-4.5 w-4.5"
      >
        <path d={icons[icon]} />
      </svg>
    </button>
  );
}

function Row({
  message: m,
  account,
  folder,
  selected,
  checked,
  onOpen,
  onCheck,
}: {
  message: Message;
  account?: Account;
  folder?: Mailbox;
  selected: boolean;
  checked: boolean;
  onOpen: () => void;
  onCheck: (range: boolean) => void;
}) {
  const weight = m.seen ? "" : "font-semibold";
  return (
    <div
      className={`flex h-full w-full items-center border-b border-zinc-100 dark:border-zinc-900 ${
        selected || checked ? "bg-brand/10 dark:bg-brand/30" : "hover:bg-zinc-50 dark:hover:bg-zinc-900"
      }`}
    >
      <span
        className="h-full w-1 shrink-0"
        style={{ backgroundColor: account?.color }}
        title={account?.displayName}
      />
      <label className="flex h-full shrink-0 cursor-pointer items-center pr-3 pl-3">
        <input
          type="checkbox"
          aria-label={`Select: ${m.subject || "(no subject)"}`}
          checked={checked}
          onChange={(e) => onCheck((e.nativeEvent as MouseEvent).shiftKey)}
        />
      </label>
      <button
        type="button"
        onClick={onOpen}
        aria-current={selected ? "true" : undefined}
        className="h-full min-w-0 flex-1 pr-4 text-left text-sm"
      >
        <div className="flex items-baseline gap-3">
          <span className={`min-w-0 flex-1 truncate ${weight}`} title={m.fromAddr}>
            {!m.seen && <span className="sr-only">Unread: </span>}
            {m.fromName || m.fromAddr || "(no sender)"}
          </span>
          {m.flagged && (
            <span role="img" aria-label="Flagged" className="text-amber-500">
              ★
            </span>
          )}
          {m.hasAttachments && <Paperclip />}
          <time
            dateTime={m.receivedAt}
            title={new Date(m.receivedAt).toLocaleString()}
            className="shrink-0 text-xs text-zinc-500"
          >
            {shortDate(m.receivedAt)}
          </time>
        </div>
        <div className="flex items-baseline gap-3">
          <p className={`min-w-0 flex-1 truncate ${weight || "text-zinc-600 dark:text-zinc-400"}`}>
            {m.subject || "(no subject)"}
          </p>
          {folder && <span className="max-w-28 shrink-0 truncate text-xs text-zinc-500">{folderLabel(folder)}</span>}
        </div>
      </button>
    </div>
  );
}

function Paperclip() {
  return (
    <svg
      role="img"
      aria-label="Has attachments"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      className="h-3.5 w-3.5 shrink-0 self-center text-zinc-500"
    >
      <path d="M21 11.5 12.5 20a5.5 5.5 0 0 1-8-8L13 3.5a3.7 3.7 0 0 1 5.3 5.3L9.8 17.2a1.8 1.8 0 0 1-2.6-2.6L15 7" />
    </svg>
  );
}

/** The time for today, otherwise the date; the year only if it is another. */
function shortDate(iso: string): string {
  const date = new Date(iso);
  const now = new Date();
  if (date.toDateString() === now.toDateString()) {
    return date.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" });
  }
  return date.toLocaleDateString(undefined, {
    day: "numeric",
    month: "short",
    year: date.getFullYear() === now.getFullYear() ? undefined : "numeric",
  });
}
