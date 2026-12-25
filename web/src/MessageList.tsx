import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { useInfiniteQuery, useQuery, type keepPreviousData } from "@tanstack/react-query";
import { useVirtualizer } from "@tanstack/react-virtual";
import { obstacle } from "./accounts.ts";
import { act, applyPending, notify, remove, showDialog, useActionState, type Target } from "./actions";
import { isBadRequest, type MessagePage } from "./api";
import { isIn, peopleText, summarize, toEntries, type Entry } from "./conversations.ts";
import ConversationView from "./ConversationView";
import { t } from "./i18n";
import MessageView from "./MessageView";
import { folderLabel } from "./folders";
import { fullDateTime, shortDate } from "./format";
import { accountsQuery, conversationQuery, mailboxesQuery, messageQuery, preferencesQuery } from "./queries";
import { navigate } from "./router";
import Reader from "./Reader";
import { pixels, useScreen, useTouch } from "./screen";
import SelectionBar, { sameAccount, type MessageActions, type Offered } from "./SelectionBar";
import { useShortcuts } from "./shortcuts";
import { Button } from "./ui/Button";
import { Chip } from "./ui/Chip";
import { errorBox } from "./ui/classes";
import { step as stepTo } from "./ui/focus.ts";
import { MessageRow, rowHeight as rowHeights } from "./ui/MessageRow";
import { useKeepInPlace } from "./useKeepInPlace";
import { useSelection } from "./useSelection";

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
  /** The name of the list. */
  title: string;
  /** On top of the list, where it stays. */
  head: ReactNode;
  /** Below it, such as the filters. The bar for selected messages takes its place. */
  tools?: ReactNode;
  /** Above the list, at its end. */
  floating?: ReactNode;
  /** Say which account each message is in. */
  showAccounts?: boolean;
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
 * The messages of a folder, of a view across accounts or of a search, with the open one
 * next to them. Phones show one or the other. Remount it to switch to another folder.
 */
export default function MessageList({
  queryKey: list,
  load,
  placeholder,
  path,
  selected,
  emptyText,
  title,
  head: top,
  tools,
  floating,
  showAccounts = false,
  onLeave,
  showFolders = false,
  keepInPlace = false,
  above,
}: Props) {
  const phone = useScreen() === "phone";
  const touch = useTouch();
  const rowHeight = useMemo(() => pixels(phone ? rowHeights.phone : rowHeights.computer), [phone]);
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
  useLayoutEffect(() => virtualizer.measure(), [virtualizer, rowHeight]);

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
  // Without a mouse, no box appears over a row, so the filters have a button for it.
  const [choosing, setChoosing] = useState(false);
  const selecting = choosing || chosen.length > 0;
  useEffect(() => setChoosing(false), [listed]);
  function endSelection() {
    setChoosing(false);
    selection.clear();
  }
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
    endSelection();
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

  const roleOf = (m: Target) => mailboxes.data?.find((b) => b.id === m.mailboxId)?.role;
  const does: MessageActions = {
    archive: (list) => {
      if (list.some((m) => roleOf(m) !== "archive")) {
        leave(list);
        void act(list, "archive");
      }
    },
    junk: (list) => {
      if (list.some((m) => roleOf(m) !== "junk")) {
        leave(list);
        void act(list, "junk");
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
  const offered = (list: Target[]): Offered => {
    const changeable = !obstacle(list, accounts.data);
    return { changeable, seenChangeable: !obstacle(list, accounts.data, true), junkable: changeable && list.some((m) => roleOf(m) !== "junk") };
  };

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
    Escape: () => (selecting ? endSelection() : selected !== undefined ? close() : onLeave?.()),
    x: () => {
      const id = selected !== undefined ? messages.find(isIn(selected))?.id : focusedId();
      if (id !== undefined && messages.some((m) => m.id === id)) {
        selection.toggle(id);
      }
    },
    e: () => ifPossible(does.archive),
    "!": () => ifPossible(does.junk),
    "#": () => ifPossible(does.remove),
    u: () => ifPossible(does.toggleSeen, true),
    s: () => ifPossible(does.toggleFlag),
  });

  // Tab leads to one row, and the arrow keys to the others. The one with the focus may be
  // out of sight, and then nothing is left of it but its number.
  const [focused, setFocused] = useState<number>();
  const inSight = (id: number | undefined) => rows.find((r) => messages[r.index]?.id === id)?.index;
  const scrolled = virtualizer.scrollOffset ?? 0;
  const tabStop = inSight(focused) ?? inSight(messages.find(isIn(selected))?.id) ?? rows.find((r) => r.start >= scrolled)?.index ?? rows[0]?.index;
  const wanted = useRef<number>(undefined);
  useEffect(() => {
    const row = wanted.current !== undefined && scroller.current?.querySelector<HTMLElement>(`[data-message="${wanted.current}"] button`);
    if (row) {
      wanted.current = undefined;
      row.focus({ preventScroll: true });
    }
  });
  function onArrow(e: KeyboardEvent) {
    const at = messages.findIndex((m) => m.id === focusedId());
    const next = e.altKey || e.ctrlKey || e.metaKey || !["ArrowDown", "ArrowUp", "Home", "End"].includes(e.key) ? undefined : stepTo(e.key, at, messages.length);
    if (next !== undefined && at >= 0) {
      e.preventDefault();
      const around = (e.key === "ArrowDown" && next < at) || (e.key === "ArrowUp" && next > at);
      if (!around) {
        wanted.current = messages[next].id;
        setFocused(messages[next].id);
        virtualizer.scrollToIndex(next);
      }
    }
  }
  // Whoever closes a message goes on where it is in the list.
  const lastOpen = useRef(selected);
  useEffect(() => {
    if (selected === undefined && lastOpen.current !== undefined && (!document.activeElement || document.activeElement === document.body)) {
      const id = messages.find(isIn(lastOpen.current))?.id;
      wanted.current = id;
      setFocused(id);
    }
    lastOpen.current = selected;
  }, [selected]);

  const text = (what: ReactNode) => <p className="p-6 text-center text-14 text-muted">{what}</p>;
  /** In place of the messages. */
  const instead = query.isPending ? (
    <span />
  ) : !query.data ? (
    isBadRequest(query.error) ? text(query.error?.message) : <p className={`m-4.5 ${errorBox}`}>{t.list.failed({ reason: query.error?.message ?? "" })}</p>
  ) : messages.length === 0 ? (
    text(emptyText)
  ) : undefined;

  const View = grouped ? ConversationView : MessageView;
  const alone = phone && selected === undefined;
  return (
    <>
      <div
        data-list
        role={alone ? "main" : "region"}
        aria-label={title}
        className={`relative min-h-0 w-full min-w-0 flex-col bg-surface-list md:box-content md:w-[clamp(18rem,36%,25rem)] md:shrink-0 md:border-r md:border-line wide:w-100 min-[100rem]:w-110 ${
          phone && !alone ? "hidden" : "flex"
        }`}
      >
        {top}
        {selecting && !instead ? (
          <SelectionBar
            chosen={all(chosen)}
            count={chosen.length}
            loaded={messages.length}
            more={hasNextPage}
            onToggleAll={selection.toggleAll}
            onEnd={endSelection}
            does={does}
            {...offered(all(chosen))}
          />
        ) : (
          tools && (
            <div role="group" aria-label={t.list.filter} className="flex shrink-0 gap-1.5 overflow-x-auto px-3.5 py-2.5 [scrollbar-width:none] md:px-4.5 md:pb-3">
              {tools}
              {touch && !instead && (
                <Chip pressed={false} onClick={() => setChoosing(true)}>
                  {t.list.choose}
                </Chip>
              )}
            </div>
          )
        )}
        <div ref={scroller} onScroll={remember} className={`min-h-0 flex-1 overflow-y-auto ${floating && !selecting ? "pb-20" : ""}`}>
          {above && <div ref={headRef}>{above}</div>}
          {instead ?? (
            <ul aria-label={t.list.messages} onKeyDown={onArrow} className="relative md:mx-2" style={{ height: virtualizer.getTotalSize() }}>
              {rows.map((row) => {
                const m = messages[row.index];
                const { conversation: c } = m;
                const account = accounts.data?.find((a) => a.id === m.accountId);
                const folder = showFolders ? mailboxes.data?.find((b) => b.id === m.mailboxId) : undefined;
                return (
                  <li
                    key={row.key}
                    data-message={m.id}
                    aria-posinset={row.index + 1}
                    aria-setsize={hasNextPage ? -1 : messages.length}
                    onFocus={() => setFocused(m.id)}
                    className="absolute inset-x-0 top-0"
                    style={{ height: rowHeight, transform: `translateY(${row.start - head}px)` }}
                  >
                    <MessageRow
                      from={(c && c.count > 1 && peopleText(c.people, t.conversation.me)) || m.fromName || m.fromAddr || t.list.noSender}
                      address={m.fromAddr}
                      subject={m.subject || t.noSubject}
                      preview={m.snippet}
                      time={shortDate(m.receivedAt)}
                      fullTime={fullDateTime(m.receivedAt)}
                      dateTime={m.receivedAt}
                      unread={!m.seen}
                      starred={m.flagged}
                      attachment={m.hasAttachments}
                      messages={c?.count}
                      account={showAccounts && account ? { name: account.displayName, color: account.color } : undefined}
                      folder={folder && folderLabel(folder)}
                      current={isIn(selected)(m)}
                      onOpen={() => open(m.id)}
                      tabStop={row.index === tabStop}
                      check={
                        touch && !selecting
                          ? undefined
                          : {
                              checked: selection.has(m.id),
                              always: selecting,
                              label: t.list.select({ subject: m.subject || t.noSubject }),
                              onChange: (range) => selection.toggle(m.id, range),
                            }
                      }
                    />
                  </li>
                );
              })}
            </ul>
          )}
          {isFetchNextPageError && (
            <div className="space-y-2 p-4 text-center text-14">
              <p>{t.list.olderFailed}</p>
              <Button onClick={() => fetchNextPage()}>{t.list.retry}</Button>
            </div>
          )}
        </div>
        {alone && !selecting && floating}
      </div>
      {selected !== undefined ? (
        <Reader
          title={title}
          messages={current}
          account={accounts.data?.find((a) => a.id === (current[0] ?? opened ?? together?.[0])?.accountId)}
          onClose={() => close()}
          does={does}
          {...offered(current)}
        >
          <View key={selected} id={selected} />
        </Reader>
      ) : (
        !phone && (
          <main className="flex min-w-0 flex-1 items-center justify-center bg-surface-read p-6 text-center text-14 text-muted">
            {messages.length > 0 && t.list.pickOne}
          </main>
        )
      )}
    </>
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
