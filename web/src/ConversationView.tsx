import { useEffect, useRef, useState, type ReactNode, type RefObject } from "react";
import { useQuery } from "@tanstack/react-query";
import { api, type ConversationMessage } from "./api";
import { middle, startAt } from "./conversations.ts";
import { fullDateTime, shortDate } from "./format";
import { folderLabel } from "./folders";
import { t } from "./i18n";
import { MessageContent } from "./MessageView";
import { conversationQuery, mailboxesQuery, messageQuery } from "./queries";
import { useShortcuts } from "./shortcuts";
import { errorBox, secondaryButton } from "./ui";

type Props = {
  /** Any message of the conversation. */
  id: number;
  onClose: () => void;
  /** Buttons for the whole conversation. */
  actions: ReactNode;
};

/** The messages of a conversation below each other. Remount it to switch to another. */
export default function ConversationView({ id, onClose, actions }: Props) {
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
    <article aria-label={t.conversation.label} className="flex min-h-0 min-w-0 flex-1 flex-col">
      <div ref={scroller} className="min-h-0 flex-1 overflow-y-auto">
        <div className="flex justify-end px-4 pt-3 lg:hidden">
          <button type="button" onClick={onClose} className={secondaryButton}>
            {t.message.back}
          </button>
        </div>
        {query.isPending && <p className="p-6 text-sm text-zinc-500">{t.loading}</p>}
        {query.isError && !list && (
          <div className="space-y-3 p-6">
            <p className={errorBox}>{query.error.message}</p>
            <button type="button" onClick={() => query.refetch()} className={secondaryButton}>
              {t.message.tryAgain}
            </button>
          </div>
        )}
        {list && list.length > 0 && (
          <>
            <header className="space-y-2 px-4 py-4 text-sm md:px-6">
              <h2 className="text-lg font-semibold break-words">{list[0].subject || t.noSubject}</h2>
              <div className="flex flex-wrap items-center gap-2">
                {actions}
                {list.length > 1 && <span className="text-xs text-zinc-500">{t.conversation.count({ n: list.length })}</span>}
              </div>
            </header>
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
                  <li key="hidden" className="border-t border-zinc-200 dark:border-zinc-800">
                    <button type="button" onClick={() => setAll(true)} className="w-full px-4 py-2 text-left text-sm text-zinc-500 underline md:px-6">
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
      className={`border-t border-zinc-200 dark:border-zinc-800 ${!only && active ? "border-l-2 border-l-brand" : !only ? "border-l-2 border-l-transparent" : ""}`}
    >
      {!only && (
        <button type="button" aria-expanded={open} onClick={onToggle} className="flex w-full items-baseline gap-3 px-4 py-2 text-left text-sm hover:bg-zinc-50 md:px-6 dark:hover:bg-zinc-900">
          <span className={`max-w-[45%] shrink-0 truncate ${m.seen ? "" : "font-semibold"}`} title={m.fromAddr}>
            {!m.seen && <span className="sr-only">{t.list.unread}</span>}
            {/* The address tells apart who only has the same name. */}
            {m.me ? t.conversation.me : m.fromName || m.fromAddr || t.list.noSender}
          </span>
          <span className="min-w-0 flex-1 truncate text-zinc-500">{open ? (!m.me && m.fromName ? m.fromAddr : "") : m.snippet}</span>
          {elsewhere && folder && <span className="max-w-28 shrink-0 truncate text-xs text-zinc-500">{folderLabel(folder)}</span>}
          <time dateTime={m.receivedAt} title={fullDateTime(m.receivedAt)} className="shrink-0 text-xs text-zinc-500">
            {shortDate(m.receivedAt)}
          </time>
        </button>
      )}
      {open && <Body message={m} active={active} scroller={scroller} showSubject={!only && plainSubject(m.subject) !== plainSubject(subject)} />}
    </li>
  );
}

/** Without "Re:" and the like. */
const plainSubject = (subject: string) => subject.replace(/^((re|aw|fwd?|wg|antw|sv|vs)(\[\d+\])?\s*:\s*)+/i, "").trim();

/** Loads the message when it comes near the screen, and marks it as read when it is there. */
function Body({ message: m, active, scroller, showSubject }: { message: ConversationMessage; active: boolean; scroller: RefObject<HTMLElement | null>; showSubject: boolean }) {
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
        <div className="space-y-3 p-6">
          <p className={errorBox}>{query.error.message}</p>
          <button type="button" onClick={() => query.refetch()} className={secondaryButton}>
            {t.message.tryAgain}
          </button>
        </div>
      ) : query.data ? (
        <MessageContent message={query.data} whole active={active} showSubject={showSubject} />
      ) : (
        <p className="p-6 text-sm text-zinc-500">{t.loading}</p>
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
