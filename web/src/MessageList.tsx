import { useEffect, useRef } from "react";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useVirtualizer } from "@tanstack/react-virtual";
import { api, type Account, type Message } from "./api";
import { messagesKey } from "./live";
import MessageView from "./MessageView";
import { navigate } from "./router";
import { errorBox, secondaryButton } from "./ui";

const rowHeight = 60;

type Props = {
  mailbox: number | "unified";
  /** Path of this list. An open message adds /m/{id}. */
  path: string;
  /** The open message. */
  selected?: number;
  emptyText: string;
};

/**
 * The messages of one mailbox, or of all inboxes, with the open one next to
 * them. Narrow windows show one or the other. Remount it to switch mailbox.
 */
export default function MessageList({ mailbox, path, selected, emptyText }: Props) {
  const accounts = useQuery({ queryKey: ["accounts"], queryFn: api.accounts });
  const query = useInfiniteQuery({
    queryKey: messagesKey(mailbox),
    queryFn: ({ pageParam }) => (mailbox === "unified" ? api.unifiedInbox(pageParam) : api.messages(mailbox, pageParam)),
    initialPageParam: "",
    getNextPageParam: (last) => last.nextCursor || undefined,
  });
  const messages = query.data?.pages.flatMap((p) => p.messages) ?? [];

  const scroller = useRef<HTMLDivElement>(null);
  const virtualizer = useVirtualizer({
    count: messages.length,
    getScrollElement: () => scroller.current,
    estimateSize: () => rowHeight,
    getItemKey: (index) => messages[index].id,
    overscan: 10,
  });
  const rows = virtualizer.getVirtualItems();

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
    navigate(`${path === "/" ? "" : path}/m/${id}`, { replace: selected !== undefined });
  }
  const close = () => navigate(path);

  useEffect(() => {
    function onKey(event: KeyboardEvent) {
      const target = event.target as HTMLElement;
      if (event.ctrlKey || event.metaKey || event.altKey || target.closest("input, textarea, select, [contenteditable]")) {
        return;
      }
      if (event.key === "Escape" && selected !== undefined) {
        close();
        return;
      }
      const step = { j: 1, k: -1 }[event.key];
      if (!step || messages.length === 0) {
        return;
      }
      const current = messages.findIndex((m) => m.id === selected);
      const next = current < 0 ? 0 : current + step;
      if (next >= 0 && next < messages.length) {
        open(messages[next].id);
        virtualizer.scrollToIndex(next);
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  if (query.isPending) {
    return null;
  }
  if (!query.data) {
    return <p className={`m-6 ${errorBox}`}>Can't load the messages: {query.error?.message}</p>;
  }
  if (messages.length === 0 && selected === undefined) {
    return <p className="p-6 text-center text-sm text-zinc-500">{emptyText}</p>;
  }
  return (
    <div className="flex min-h-0 flex-1">
      <div
        ref={scroller}
        tabIndex={0}
        aria-label="Messages"
        role="region"
        className={`min-h-0 w-full overflow-y-auto border-zinc-200 lg:block lg:w-80 lg:shrink-0 lg:border-r xl:w-96 dark:border-zinc-800 ${
          selected === undefined ? "" : "hidden"
        }`}
      >
        <ul className="relative" style={{ height: virtualizer.getTotalSize() }}>
          {rows.map((row) => (
            <li
              key={row.key}
              aria-posinset={row.index + 1}
              aria-setsize={hasNextPage ? -1 : messages.length}
              className="absolute inset-x-0 top-0"
              style={{ height: rowHeight, transform: `translateY(${row.start}px)` }}
            >
              <Row
                message={messages[row.index]}
                account={accounts.data?.find((a) => a.id === messages[row.index].accountId)}
                selected={messages[row.index].id === selected}
                onOpen={() => open(messages[row.index].id)}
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
      {selected !== undefined ? (
        <MessageView key={selected} id={selected} onClose={close} />
      ) : (
        <p className="hidden flex-1 items-center justify-center p-6 text-sm text-zinc-500 lg:flex">
          Select a message, or press j to open the first one.
        </p>
      )}
    </div>
  );
}

function Row({
  message: m,
  account,
  selected,
  onOpen,
}: {
  message: Message;
  account?: Account;
  selected: boolean;
  onOpen: () => void;
}) {
  const weight = m.seen ? "" : "font-semibold";
  return (
    <button
      type="button"
      onClick={onOpen}
      aria-current={selected ? "true" : undefined}
      className={`flex h-full w-full items-center gap-3 border-b border-zinc-100 pr-4 text-left dark:border-zinc-900 ${
        selected ? "bg-brand/10 dark:bg-brand/30" : "hover:bg-zinc-50 dark:hover:bg-zinc-900"
      }`}
    >
      <span
        className="h-full w-1 shrink-0"
        style={{ backgroundColor: account?.color }}
        title={account?.displayName}
      />
      <div className="min-w-0 flex-1 text-sm">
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
        <p className={`truncate ${weight || "text-zinc-600 dark:text-zinc-400"}`}>{m.subject || "(no subject)"}</p>
      </div>
    </button>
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
