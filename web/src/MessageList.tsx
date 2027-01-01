import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { useQuery, type keepPreviousData } from "@tanstack/react-query";
import { useVirtualizer } from "@tanstack/react-virtual";
import { applyPending, notify, useActionState, type Target } from "./actions";
import { isBadRequest, type MessagePage } from "./api";
import { isIn, peopleText, summarize, toEntries, type Entry, type Known } from "./conversations.ts";
import ConversationView from "./ConversationView";
import { draggable, holdable } from "./dragging";
import { insteadOfForm } from "./drafts";
import { useHoldable } from "./holding.ts";
import { t } from "./i18n";
import { ListDivider, listColumn } from "./ListDivider";
import MessageView from "./MessageView";
import { folderLabel } from "./folders";
import { useTimes } from "./later";
import { conversationQuery, mailboxesQuery, messageQuery, preferencesQuery } from "./queries";
import { navigate, usePageState } from "./router";
import Reader from "./Reader";
import { pixels, useScreen, useTouch } from "./screen";
import { ScrollDate, useHeldBar, useScrolledFar } from "./ScrollDate";
import SelectionBar from "./SelectionBar";
import { markOf } from "./sharing";
import { useShortcuts } from "./shortcuts";
import { Button } from "./ui/Button";
import { Chip } from "./ui/Chip";
import { errorBox } from "./ui/classes";
import { EmptyRow, MessageRow, rowHeight as rowHeights } from "./ui/MessageRow";
import { SwipeRow, type SwipeActions } from "./ui/SwipeRow";
import { useBlocks, type Part } from "./useBlocks";
import { useKeepInPlace } from "./useKeepInPlace";
import { useMessageActions } from "./useMessageActions";
import { focusedRow, useRowFocus } from "./useRowFocus";
import { useSelection } from "./useSelection";
import { useTagsOf } from "./tags.ts";
import { useOrigin } from "./useShares";

type Props = {
  /** Names what is listed. It has to begin with "messages". */
  queryKey: readonly unknown[];
  load: (part: Part, signal: AbortSignal, grouped: boolean) => Promise<MessagePage>;
  /** What to show until a new queryKey is loaded. */
  placeholder?: typeof keepPreviousData;
  /** Path of this list. An open message adds /m/{id}. */
  path: string;
  /** The open message, or the one that the form for writing was opened from. */
  selected?: number;
  /** That form. It takes the place of the message. */
  writing?: ReactNode;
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
  /** What is shown in the place of messages, which are not loaded then. */
  other?: ReactNode;
};

/** In pixels. Firefox stops at 17.9 million, and the others at 33. */
const maxHeight = 15_000_000;

/** What a page of the mail remembers of where its message was opened. */
export type OpenedFrom = { openedFrom?: "contact" | "later" };

/**
 * The messages of a folder, of a view across accounts or of a search, with the open one
 * next to them. Phones show one or the other. Remount it to switch to another folder.
 */
export default function MessageList({
  queryKey: list,
  load,
  placeholder,
  path,
  selected: marked,
  writing,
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
  other,
}: Props) {
  /** The message that is open. While someone writes, it is only marked in the list. */
  const selected = writing || other ? undefined : marked;
  const isOpen = selected !== undefined || !!writing;
  const phone = useScreen() === "phone";
  const touch = useTouch();
  const rowHeight = useMemo(() => pixels(phone ? rowHeights.phone : rowHeights.computer), [phone]);
  const originOf = useOrigin();
  const tagsOf = useTagsOf();
  const grouped = useQuery(preferencesQuery).data?.conversations ?? true;
  const queryKey = [...list, grouped];
  const listed = JSON.stringify(queryKey);
  const { pending } = useActionState();
  const toRows = useCallback(
    (pages: { before: string; page: MessagePage }[]) => {
      const known: Known = new Map();
      const entries = pages.map(({ before, page }) => [before, toEntries(page.messages, grouped, known)] as const);
      return new Map(entries.map(([before, list]) => [before, summarize(list, (members) => applyPending(members, pending))]));
    },
    [grouped, pending],
  );
  const blocks = useBlocks<Entry>({ queryKey, load: (part, signal) => load(part, signal, grouped), enabled: !other, placeholder, toRows });
  const { first: query, rows: lines } = blocks;
  /** Those that are loaded. In lines, each is at its place, with nothing where others are to be loaded. */
  const messages = useMemo(() => lines.filter((m) => m !== undefined), [lines]);

  const scroller = useRef<HTMLDivElement>(null);
  useHoldable(scroller);
  const [headRef, head] = useHeight();
  // Browsers draw nothing that is higher. That is about 200,000 lines.
  const count = Math.min(lines.length, Math.floor(maxHeight / rowHeight));
  const keyOf = useCallback((index: number) => lines[index]?.id ?? `line ${index}`, [lines]);
  const virtualizer = useVirtualizer({
    count,
    getScrollElement: () => scroller.current,
    estimateSize: () => rowHeight,
    getItemKey: keyOf,
    overscan: 10,
    scrollMargin: head,
  });
  const rows = virtualizer.getVirtualItems();
  useLayoutEffect(() => virtualizer.measure(), [virtualizer, rowHeight]);

  // The first line that can be seen, and from when it is.
  const seen = Math.min(count - 1, Math.max(0, Math.floor(((virtualizer.scrollOffset ?? 0) - head) / rowHeight)));
  const seenAt = lines[seen] ? lines[seen].returnedAt || lines[seen].receivedAt : blocks.timeAt(seen);
  const heldBar = useHeldBar(scroller);
  const scrolledFar = useScrolledFar(scroller);
  blocks.useShown(rows[0]?.index ?? 0, rows.at(-1)?.index ?? 0);

  const remember = useKeepInPlace(scroller, lines, {
    list: listed,
    rowHeight,
    head,
    active: keepInPlace,
    messageOpen: isOpen,
  });

  function open(id: number) {
    // Only the first message is a step in the history, so that going back
    // leads to the list and not through everything that was read.
    const to = `${path === "/" ? "" : path}/m/${id}`;
    navigate(to, writing ? insteadOfForm() : { replace: selected !== undefined, state: window.history.state });
  }
  // A message that was opened from a contact, or from what was put away, leads back there, also after others were read.
  const from = usePageState<OpenedFrom>()?.openedFrom;
  function close(gone = false) {
    if (from && !gone) {
      window.history.back();
    } else {
      navigate(path, { replace: gone, state: from ? null : window.history.state });
    }
  }

  const mailboxes = useQuery(mailboxesQuery);
  const selection = useSelection(lines, listed, blocks.fill);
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
    return selected !== undefined ? current : all(messages.filter((m) => m.id === focusedRow("message")));
  }

  /** After messages went away, the next one opens instead of the open one. */
  function leave(gone: Target[], keepSelection = false) {
    if (!keepSelection) {
      endSelection();
    }
    if (selected === undefined || !gone.some((m) => m.id === selected || current.some((c) => c.id === m.id))) {
      return;
    }
    const stays = (e: Entry) => !e.members.every((m) => gone.some((g) => g.id === m.id));
    const index = messages.findIndex(isIn(selected));
    const next = index < 0 ? undefined : (messages.slice(index).find(stays) ?? messages.slice(0, index).findLast(stays));
    if (next) {
      open(next.id);
    } else {
      close(true);
    }
  }

  // The list goes on while something is dragged, so what counts is how it is in the end.
  const latest = useRef(leave);
  latest.current = leave;
  /** One that is selected takes the others with it. Any other goes alone, and the selection stays. */
  const drag = (m: Entry) => {
    const together = selection.has(m.id);
    const messages = together ? all(chosen) : m.members;
    return {
      what: { messages },
      label: messages.length > 1 ? t.conversation.count({ n: messages.length }) : m.subject || t.noSubject,
      leave: (gone: Target[]) => latest.current(gone, !together),
    };
  };

  const { does, ifPossible, offered } = useMessageActions({ leave, endSelection });
  /** What a finger finds next to a row. */
  const aside = (list: Target[]): SwipeActions => {
    const { changeable, seenChangeable, isJunk } = offered(list);
    const [unread, starred] = [list.some((m) => !m.seen), list.every((m) => m.flagged)];
    const archived = list.every((m) => mailboxes.data?.find((b) => b.id === m.mailboxId)?.role === "archive");
    return {
      start: [
        ...(seenChangeable ? [{ label: unread ? t.list.swipe.read : t.list.swipe.unread, icon: "envelope", look: "main", run: () => does.toggleSeen(list) } as const] : []),
        ...(changeable ? [{ label: starred ? t.list.swipe.unflag : t.list.swipe.flag, icon: "starred", run: () => does.toggleFlag(list) } as const] : []),
      ],
      end: changeable
        ? [
            ...(isJunk ? [{ label: t.message.notJunk, icon: "inbox", run: () => does.junk(list) } as const] : archived ? [] : [{ label: t.archive, icon: "archive", run: () => does.archive(list) } as const]),
            { label: t.delete, icon: "trash", look: "danger", run: () => does.remove(list) },
          ]
        : [],
    };
  };
  const shortcut = (run: (list: Target[]) => void, toggleSeen = false) => () => ifPossible(targets(), run, toggleSeen);

  function step(by: number) {
    const index = lines.findIndex((m) => m && isIn(selected)(m));
    const next = index < 0 ? 0 : index + by;
    if (next >= 0 && next < count) {
      const line = lines[next];
      if (line) {
        open(line.id);
      }
      virtualizer.scrollToIndex(next); // which also loads what is not there yet
    }
  }
  const shortcuts = {
    j: () => step(1),
    k: () => step(-1),
    x: () => {
      const id = selected !== undefined ? messages.find(isIn(selected))?.id : focusedRow("message");
      if (id !== undefined && messages.some((m) => m.id === id)) {
        selection.toggle(id);
      }
    },
    e: shortcut(does.archive),
    v: shortcut(does.move),
    t: shortcut(does.tag),
    z: shortcut((list) => (offered(list).canPutAway ? does.putAway(list) : notify(t.putAway.notHere, true))),
    "!": shortcut(does.junk),
    "#": shortcut(does.remove),
    u: shortcut(does.toggleSeen, true),
    s: shortcut(does.toggleFlag),
  };
  useShortcuts({
    Escape: () => (selecting ? endSelection() : selected !== undefined ? close() : !writing && onLeave?.()),
    // While someone writes, a key next to a field must not change or close anything.
    ...(!writing && shortcuts),
  });

  const times = useTimes();
  const { tabStop, onKeyDown, onFocus } = useRowFocus({
    virtualizer,
    scroller,
    kind: "message",
    ids: useMemo(() => lines.map((m) => m?.id), [lines]),
    open: messages.find(isIn(marked))?.id,
    isOpen,
    writing: !!writing,
    hidden: phone && isOpen,
  });

  const openOne = current[0] ?? opened ?? together?.[0];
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
  const alone = phone && !isOpen;
  return (
    <>
      <div
        data-list
        tabIndex={-1}
        role={alone ? "main" : "region"}
        aria-label={title}
        className={`relative min-h-0 w-full min-w-0 flex-col bg-surface-list outline-none ${listColumn.medium} ${
          phone && !alone ? "hidden" : "flex"
        }`}
      >
        {top}
        {selecting && !instead ? (
          <SelectionBar
            chosen={all(chosen)}
            count={chosen.length}
            loaded={messages.length}
            more={blocks.open || messages.length < lines.length}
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
        {other ?? (
          <div ref={scroller} onScroll={remember} className={`min-h-0 flex-1 overflow-y-auto ${floating && !selecting ? "pb-20" : ""}`}>
            {above && <div ref={headRef}>{above}</div>}
            {instead ?? (
              <ul aria-label={t.list.messages} onKeyDown={onKeyDown} className="relative md:mx-2" style={{ height: virtualizer.getTotalSize() }}>
                {rows.map((row) => {
                  const m = lines[row.index];
                  const place = { height: rowHeight, transform: `translateY(${row.start - head}px)` };
                  if (!m) {
                    return (
                      <li key={row.key} aria-hidden data-empty className="absolute inset-x-0 top-0" style={place}>
                        <EmptyRow />
                      </li>
                    );
                  }
                  const { conversation: c } = m;
                  const origin = showAccounts ? originOf(m) : undefined;
                  const folder = showFolders ? mailboxes.data?.find((b) => b.id === m.mailboxId) : undefined;
                  return (
                    <li
                      key={row.key}
                      data-message={m.id}
                      {...draggable(() => drag(m), () => selection.toggle(m.id))}
                      aria-posinset={row.index + 1}
                      aria-setsize={blocks.open ? -1 : lines.length}
                      onFocus={() => onFocus(m.id)}
                      className={`absolute inset-x-0 top-0 ${holdable}`}
                      style={place}
                    >
                      <SwipeRow actions={selecting ? undefined : () => aside(m.members)}>
                        <MessageRow
                          from={(c && c.count > 1 && peopleText(c.people, t.conversation.me)) || m.fromName || m.fromAddr || t.list.noSender}
                          address={m.fromAddr}
                          subject={m.subject || t.noSubject}
                          preview={m.snippet}
                          {...times(m)}
                          unread={!m.seen}
                          starred={m.flagged}
                          tags={tagsOf(m)}
                          attachment={m.hasAttachments}
                          messages={c?.count}
                          account={origin && markOf(origin)}
                          folder={[origin?.shared?.owner, folder && folderLabel(folder)].filter(Boolean).join(" · ") || undefined}
                          current={isIn(marked)(m)}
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
                      </SwipeRow>
                    </li>
                  );
                })}
              </ul>
            )}
            {blocks.failed && (
              <div className="sticky bottom-0 space-y-2 border-t border-line bg-surface-list p-4 text-center text-14">
                <p>{t.list.olderFailed}</p>
                <Button onClick={blocks.retry}>{t.list.retry}</Button>
              </div>
            )}
          </div>
        )}
        {!other && !instead && seenAt && (heldBar || scrolledFar || !lines[seen]) && <ScrollDate scroller={scroller} at={seenAt} below={alone && !selecting && floating ? 72 : 0} />}
        {alone && !selecting && floating}
      </div>
      {!phone && <ListDivider />}
      {writing ? (
        writing
      ) : selected !== undefined ? (
        <Reader
          title={title}
          messages={current}
          origin={openOne && originOf(openOne)}
          back={from === "contact" ? t.contacts.backToContact : from ? t.putAway.back : t.message.back}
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
