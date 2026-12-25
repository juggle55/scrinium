import { useEffect, useRef, useState, type RefObject } from "react";
import { useQuery } from "@tanstack/react-query";
import { api, type ConversationMessage } from "./api";
import { middle, startAt } from "./conversations.ts";
import { fullDateTime, shortDate } from "./format";
import { folderLabel } from "./folders";
import { t } from "./i18n";
import { AccountTag } from "./OriginTag";
import { Loading, LoadFailed, MessageContent, SenderAvatar } from "./MessageView";
import { conversationQuery, mailboxesQuery, messageQuery } from "./queries";
import { useShortcuts } from "./shortcuts";

/** The messages of a conversation below each other. Remount it to switch to another. */
export default function ConversationView({ id }: { /** Any message of it. */ id: number }) {
  const query = useQuery(conversationQuery(id));
  const list = query.data;

  // Unread messages and the last one are open at first, and what arrives while
  // reading. After that, only the user opens and closes.
  const atFirst = useRef(new Map<number, boolean>());
  list?.forEach((m, i) => {
    if (!atFirst.current.has(m.id)) {
      atFirst.current.set(m.id, !m.seen || i === list.length - 1 || m.id === id);
    }
  });
  const [changed, setChanged] = useState<ReadonlyMap<number, boolean>>(new Map());
  const isOpen = (m: number) => changed.get(m) ?? atFirst.current.get(m) ?? false;
  const setOpen = (m: number, open: boolean) => setChanged((before) => new Map(before).set(m, open));

  const [all, setAll] = useState(false);
  const hidden = list && !all ? middle(list, isOpen) : new Set<number>();

  /** What the keyboard concerns. */
  const [active, setActive] = useState(id);
  const scroller = useRef<HTMLDivElement>(null);
  const show = (m: number, focus: boolean) => {
    const item = scroller.current?.querySelector<HTMLElement>(`[data-item="${m}"]`);
    item?.scrollIntoView({ block: "start" });
    if (focus) {
      item?.querySelector<HTMLElement>("button")?.focus({ preventScroll: true });
    }
  };
  const loaded = !!list;
  useEffect(() => {
    if (list) {
      const start = startAt(list, id);
      setActive(start);
      if (start !== list[0]?.id) {
        show(start, false);
      }
    }
  }, [loaded]);

  const step = (by: number) => {
    const shown = list?.filter((m) => !hidden.has(m.id)) ?? [];
    const next = shown[shown.findIndex((m) => m.id === active) + by];
    if (next) {
      setActive(next.id);
      setOpen(next.id, true);
      show(next.id, true);
    }
  };
  useShortcuts({ n: () => step(1), p: () => step(-1) });

  let button = false;
  return (
    <article data-open aria-label={t.conversation.label} className="flex min-h-0 flex-1 flex-col">
      <div ref={scroller} className="min-h-0 flex-1 overflow-y-auto">
        {query.isPending && <Loading />}
        {query.isError && !list && <LoadFailed error={query.error} onRetry={() => query.refetch()} />}
        {list && list.length > 0 && (
          <>
            {list.length > 1 && (
              <header className="px-5 pt-4.5 pb-4 md:px-6 md:pt-7 wide:px-10">
                <h1 className="text-22 font-bold break-words wide:text-26">{list[0].subject || t.noSubject}</h1>
                <p className="mt-1 flex items-center gap-2 text-13 text-muted">
                  {t.conversation.count({ n: list.length })}
                  <span className="max-md:hidden">
                    <AccountTag of={list[0]} />
                  </span>
                </p>
              </header>
            )}
            <ol aria-label={t.conversation.messages}>
              {list.map((m) => {
                if (!hidden.has(m.id)) {
                  return (
                    <Item
                      key={m.id}
                      message={m}
                      subject={list[0].subject}
                      elsewhere={m.mailboxId !== (list.find((x) => x.id === id)?.mailboxId ?? m.mailboxId)}
                      open={isOpen(m.id)}
                      active={m.id === active}
                      only={list.length === 1}
                      scroller={scroller}
                      onToggle={() => setOpen(m.id, !isOpen(m.id))}
                      onActive={() => setActive(m.id)}
                    />
                  );
                }
                if (button) {
                  return null;
                }
                button = true;
                return (
                  <li key="hidden" className="border-t border-line">
                    <button type="button" onClick={() => setAll(true)} className="min-h-11 w-full px-5 text-left text-14 text-muted underline max-md:min-h-12 md:px-6 wide:px-10">
                      {t.conversation.showMiddle({ n: hidden.size })}
                    </button>
                  </li>
                );
              })}
            </ol>
          </>
        )}
      </div>
    </article>
  );
}

type ItemProps = {
  message: ConversationMessage;
  /** The one of the conversation. */
  subject: string;
  /** It is in another folder than the message that was opened. */
  elsewhere: boolean;
  open: boolean;
  active: boolean;
  only: boolean;
  scroller: RefObject<HTMLElement | null>;
  onToggle: () => void;
  onActive: () => void;
};

function Item({ message: m, subject, elsewhere, open, active, only, scroller, onToggle, onActive }: ItemProps) {
  const folder = useQuery({ ...mailboxesQuery, enabled: elsewhere }).data?.find((b) => b.id === m.mailboxId);
  return (
    <li
      data-item={m.id}
      onFocus={onActive}
      onPointerDown={onActive}
      className={only ? "" : `relative border-t border-line ${active ? "before:absolute before:inset-y-0 before:left-0 before:w-0.75 before:bg-accent" : ""}`}
    >
      {!only && (
        <button type="button" aria-expanded={open} onClick={onToggle} className="flex min-h-12 w-full items-center gap-3 px-5 py-2 text-left text-14 hover:bg-selected/40 focus-visible:-outline-offset-2 md:px-6 wide:px-10">
          <SenderAvatar from={{ name: m.fromName, addr: m.fromAddr }} size={28} />
          <span className={`max-w-[45%] shrink-0 truncate ${m.seen ? "" : "font-semibold"}`} title={m.fromAddr}>
            {!m.seen && <span className="sr-only">{t.list.unread}</span>}
            {/* The address tells apart who only has the same name. */}
            {m.me ? t.conversation.me : m.fromName || m.fromAddr || t.list.noSender}
          </span>
          <span className="min-w-0 flex-1 truncate text-muted">{open ? (!m.me && m.fromName ? m.fromAddr : "") : m.snippet}</span>
          {elsewhere && folder && <span className="max-w-28 shrink-0 truncate text-12 text-muted">{folderLabel(folder)}</span>}
          <time dateTime={m.receivedAt} title={fullDateTime(m.receivedAt)} className="shrink-0 text-12 text-muted">
            {shortDate(m.receivedAt)}
          </time>
        </button>
      )}
      {open && <Body message={m} active={active} scroller={scroller} only={only} showSubject={plainSubject(m.subject) !== plainSubject(subject)} />}
    </li>
  );
}

/** Without "Re:" and the like. */
const plainSubject = (subject: string) => subject.replace(/^((re|aw|fwd?|wg|antw|sv|vs)(\[\d+\])?\s*:\s*)+/i, "").trim();

/** Loads the message when it comes near the screen, and marks it as read when it is there. */
function Body({ message: m, active, only, scroller, showSubject }: Pick<ItemProps, "message" | "active" | "only" | "scroller"> & { showSubject: boolean }) {
  const ref = useRef<HTMLDivElement>(null);
  const near = useOnScreen(ref, scroller, "300px");
  const visible = useOnScreen(ref, scroller, "0px");
  const query = useQuery({ ...messageQuery(m.id), enabled: near });
  const read = visible && query.isSuccess;
  useEffect(() => {
    if (read) {
      api.messageOpened(m.id).catch(() => {}); // it can still be read
    }
  }, [read, m.id]);
  return (
    <div ref={ref} className={query.data ? "" : "min-h-48"}>
      {query.isError ? (
        <LoadFailed error={query.error} onRetry={() => query.refetch()} />
      ) : query.data ? (
        <MessageContent message={query.data} active={active} whole among={!only} showSubject={only || showSubject} />
      ) : (
        only ? <Loading /> : <p className="px-5 py-3 text-14 text-muted md:px-6 wide:px-10">{t.loading}</p>
      )}
    </div>
  );
}

/** True from the first time on. */
function useOnScreen(ref: RefObject<HTMLElement | null>, scroller: RefObject<HTMLElement | null>, margin: string): boolean {
  const [was, setWas] = useState(false);
  useEffect(() => {
    if (was || !ref.current) {
      return;
    }
    const observer = new IntersectionObserver((entries) => entries.some((e) => e.isIntersecting) && setWas(true), {
      root: scroller.current,
      rootMargin: `${margin} 0px`,
    });
    observer.observe(ref.current);
    return () => observer.disconnect();
  }, [was]);
  return was;
}
