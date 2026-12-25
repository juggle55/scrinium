import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { useInfiniteQuery, useQuery, type keepPreviousData } from "@tanstack/react-query";
import { useVirtualizer } from "@tanstack/react-virtual";
import { obstacle } from "./accounts.ts";
import { act, applyPending, notify, remove, showDialog, useActionState, type Target } from "./actions";
import { isBadRequest, type MessagePage } from "./api";
import { isIn, summarize, toEntries, type Entry } from "./conversations.ts";
import ConversationView from "./ConversationView";
import { t } from "./i18n";
import MessageRow from "./MessageRow";
import MessageView from "./MessageView";
import { accountsQuery, conversationQuery, mailboxesQuery, messageQuery, preferencesQuery } from "./queries";
import { navigate } from "./router";
import SelectionBar, { sameAccount, type MessageActions } from "./SelectionBar";
import { useShortcuts } from "./shortcuts";
import { errorBox, secondaryButton } from "./ui";
import { useKeepInPlace } from "./useKeepInPlace";
import { useSelection } from "./useSelection";

const rowHeight = 60;

type Props = {
  /** Names what is listed. It has to begin with "messages". */
  queryKey: readonly unknown[];
  load: (before: string, signal: AbortSignal, grouped: boolean) => Promise<MessagePage>;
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
  /** Scrolls with the messages, above them. */
  above?: ReactNode;
};

/**
 * The messages of a mailbox, of all inboxes or of a search, with the open one
 * next to them. Narrow windows show one or the other. Remount it to switch to
 * another mailbox.
 */
export default function MessageList({
  queryKey: list,
  load,
  placeholder,
  path,
  selected,
  emptyText,
  onLeave,
  showFolders = false,
  keepInPlace = false,
  above,
}: Props) {
  const accounts = useQuery(accountsQuery);
  const grouped = useQuery(preferencesQuery).data?.conversations ?? true;
  const queryKey = [...list, grouped];
  const query = useInfiniteQuery({
    queryKey,
    queryFn: ({ pageParam, signal }) => load(pageParam, signal, grouped),
    placeholderData: placeholder,
    initialPageParam: "",
    getNextPageParam: (last) => last.nextCursor || undefined,
  });
  const listed = JSON.stringify(queryKey);
  const { pending } = useActionState();
  const messages = useMemo(
    () => summarize(toEntries(query.data?.pages.flatMap((p) => p.messages) ?? [], grouped), (members) => applyPending(members, pending)),
    [query.data, pending, grouped],
  );

  const scroller = useRef<HTMLDivElement>(null);
  const [headRef, head] = useHeight();
  const virtualizer = useVirtualizer({
    count: messages.length,
    getScrollElement: () => scroller.current,
    estimateSize: () => rowHeight,
    getItemKey: (index) => messages[index].id,
    overscan: 10,
    scrollMargin: head,
  });
  const rows = virtualizer.getVirtualItems();

  const remember = useKeepInPlace(scroller, messages, {
    list: listed,
    rowHeight,
    head,
    active: keepInPlace,
    messageOpen: selected !== undefined,
  });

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

  const mailboxes = useQuery(mailboxesQuery);
  const selection = useSelection(messages, listed);
  const { chosen } = selection;
  useEffect(() => {
    // In braces: newer browsers return a promise, which React would call.
    scroller.current?.scrollTo(0, 0);
  }, [listed]);

  // A message opened by its address may not be in the loaded part of the list.
  const opened = useQuery({
    ...messageQuery(selected ?? 0),
    enabled: false, // MessageView loads it
  }).data;
  const together = useQuery({ ...conversationQuery(selected ?? 0), enabled: false }).data; // the same with ConversationView
  const place = together?.find((m) => m.id === selected)?.mailboxId;
  const current: Target[] =
    messages.find(isIn(selected))?.members ??
    (grouped ? applyPending(together?.filter((m) => m.mailboxId === place) ?? [], pending) : opened ? [{ ...opened, seen: true, flagged: false }] : []);

  /** What a shortcut applies to: the selection, the open or the focused message. */
  function targets(): Target[] {
    if (chosen.length > 0) {
      return all(chosen);
    }
    return selected !== undefined ? current : all(messages.filter((m) => m.id === focusedId()));
  }

  /** After messages went away, the next one opens instead of the open one. */
  function leave(gone: Target[]) {
    selection.clear();
    if (selected === undefined || !gone.some((m) => m.id === selected || current.some((c) => c.id === m.id))) {
      return;
    }
    const stays = (e: Entry) => !e.members.every((m) => gone.some((g) => g.id === m.id));
    const index = messages.findIndex(isIn(selected));
    const next = index < 0 ? undefined : (messages.slice(index).find(stays) ?? messages.slice(0, index).reverse().find(stays));
    if (next) {
      open(next.id);
    } else {
      close(true);
    }
  }

  const does: MessageActions = {
    archive: (list) => {
      if (list.some((m) => mailboxes.data?.find((b) => b.id === m.mailboxId)?.role !== "archive")) {
        leave(list);
        void act(list, "archive");
      }
    },
    remove: (list) => remove(list, () => leave(list)),
    move: (list) => {
      if (list.length > 0 && sameAccount(list)) {
        showDialog({ kind: "move", messages: list, onDone: () => leave(list) });
      }
    },
    toggleSeen: (list) => void act(list, list.some((m) => !m.seen) ? "seen" : "unseen"),
    toggleFlag: (list) => void act(list, list.some((m) => !m.flagged) ? "flag" : "unflag"),
  };

  /** For a shortcut, which has no button that could be missing. */
  function ifPossible(run: (list: Target[]) => void, toggleSeen = false) {
    const list = targets();
    const reason = obstacle(list, accounts.data, toggleSeen);
    if (reason) {
      notify(t.actions[reason], true);
    } else {
      run(list);
    }
  }
  const offered = (list: Target[]) => ({ changeable: !obstacle(list, accounts.data), seenChangeable: !obstacle(list, accounts.data, true) });

  function step(by: number) {
    const index = messages.findIndex(isIn(selected));
    const next = index < 0 ? 0 : index + by;
    if (next >= 0 && next < messages.length) {
      open(messages[next].id);
      virtualizer.scrollToIndex(next);
    }
  }
  useShortcuts({
    j: () => step(1),
    k: () => step(-1),
    Escape: () => (chosen.length > 0 ? selection.clear() : selected !== undefined ? close() : onLeave?.()),
    x: () => {
      const id = selected !== undefined ? messages.find(isIn(selected))?.id : focusedId();
      if (id !== undefined && messages.some((m) => m.id === id)) {
        selection.toggle(id);
      }
    },
    e: () => ifPossible(does.archive),
    "#": () => ifPossible(does.remove),
    u: () => ifPossible(does.toggleSeen, true),
    s: () => ifPossible(does.toggleFlag),
  });

  const View = grouped ? ConversationView : MessageView;
  const { changeable, seenChangeable } = offered(current);
  const buttons = current.length > 0 && (
    <>
      {changeable && (
        <>
          <TextButton onClick={() => does.archive(current)}>{t.archive}</TextButton>
          <TextButton onClick={() => does.remove(current)}>{t.delete}</TextButton>
          <TextButton onClick={() => does.move(current)}>{t.move}</TextButton>
        </>
      )}
      {seenChangeable && (
        <TextButton onClick={() => does.toggleSeen(current)}>{current.some((m) => !m.seen) ? t.list.markRead : t.list.markUnread}</TextButton>
      )}
      {changeable && <TextButton onClick={() => does.toggleFlag(current)}>{current.some((m) => !m.flagged) ? t.list.flag : t.list.unflag}</TextButton>}
    </>
  );

  /** In place of the messages. */
  const instead = (text: ReactNode) =>
    above ? (
      <div className="min-h-0 flex-1 overflow-y-auto">
        {above}
        {text}
      </div>
    ) : (
      text
    );
  if (query.isPending) {
    return instead(null);
  }
  if (!query.data) {
    if (isBadRequest(query.error)) {
      return <p className="p-6 text-center text-sm text-zinc-500">{query.error?.message}</p>;
    }
    return instead(<p className={`m-6 ${errorBox}`}>{t.list.failed({ reason: query.error?.message ?? "" })}</p>);
  }
  if (messages.length === 0 && selected === undefined) {
    return instead(<p className="p-6 text-center text-sm text-zinc-500">{emptyText}</p>);
  }
  return (
    <div className="flex min-h-0 flex-1">
      <div
        data-list
        className={`min-h-0 w-full flex-col border-zinc-200 lg:flex lg:w-80 lg:shrink-0 lg:border-r xl:w-96 dark:border-zinc-800 ${
          selected === undefined ? "flex" : "hidden"
        }`}
      >
        <SelectionBar
          chosen={all(chosen)}
          count={chosen.length}
          loaded={messages.length}
          more={hasNextPage}
          onToggleAll={selection.toggleAll}
          does={does}
          {...offered(all(chosen))}
        />
        <div ref={scroller} onScroll={remember} tabIndex={0} aria-label={t.list.messages} role="region" className="min-h-0 flex-1 overflow-y-auto">
          {above && <div ref={headRef}>{above}</div>}
          <ul className="relative" style={{ height: virtualizer.getTotalSize() }}>
            {rows.map((row) => {
              const m = messages[row.index];
              return (
                <li
                  key={row.key}
                  data-message={m.id}
                  aria-posinset={row.index + 1}
                  aria-setsize={hasNextPage ? -1 : messages.length}
                  className="absolute inset-x-0 top-0"
                  style={{ height: rowHeight, transform: `translateY(${row.start - head}px)` }}
                >
                  <MessageRow
                    message={m}
                    folder={showFolders ? mailboxes.data?.find((b) => b.id === m.mailboxId) : undefined}
                    account={accounts.data?.find((a) => a.id === m.accountId)}
                    selected={isIn(selected)(m)}
                    checked={selection.has(m.id)}
                    onOpen={() => open(m.id)}
                    onCheck={(range) => selection.toggle(m.id, range)}
                  />
                </li>
              );
            })}
          </ul>
          {isFetchNextPageError && (
            <p className="p-4 text-center text-sm">
              {t.list.olderFailed}{" "}
              <button type="button" onClick={() => fetchNextPage()} className={secondaryButton}>
                {t.list.retry}
              </button>
            </p>
          )}
        </div>
      </div>
      {selected !== undefined ? (
        <View key={selected} id={selected} onClose={() => close()} actions={buttons} />
      ) : (
        <p className="hidden flex-1 items-center justify-center p-6 text-sm text-zinc-500 lg:flex">
          {t.list.pickOne}
        </p>
      )}
    </div>
  );
}

/** The messages of several lines. */
const all = (entries: Entry[]): Target[] => entries.flatMap((e) => e.members);

/** The height of an element, also after it changes. */
function useHeight(): [ref: (element: HTMLElement | null) => void, height: number] {
  const [height, setHeight] = useState(0);
  const observer = useRef<ResizeObserver>(undefined);
  const ref = useCallback((element: HTMLElement | null) => {
    observer.current?.disconnect();
    if (!element) {
      setHeight(0);
      return;
    }
    setHeight(element.offsetHeight);
    observer.current = new ResizeObserver(() => setHeight(element.offsetHeight));
    observer.current.observe(element);
  }, []);
  return [ref, height];
}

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
