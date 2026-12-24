import type { Account, Mailbox } from "./api";
import { peopleText, type Entry } from "./conversations.ts";
import { folderLabel } from "./folders";
import { fullDateTime, shortDate } from "./format";
import { t } from "./i18n";

/** A message or a conversation in the list. */
export default function MessageRow({
  message: m,
  account,
  folder,
  selected,
  checked,
  onOpen,
  onCheck,
}: {
  message: Entry;
  account?: Account;
  folder?: Mailbox;
  selected: boolean;
  checked: boolean;
  onOpen: () => void;
  onCheck: (range: boolean) => void;
}) {
  const c = m.conversation;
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
          aria-label={t.list.select({ subject: m.subject || t.noSubject })}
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
            {!m.seen && <span className="sr-only">{t.list.unread}</span>}
            {(c && c.count > 1 && peopleText(c.people, t.conversation.me)) || m.fromName || m.fromAddr || t.list.noSender}
          </span>
          {c && c.count > 1 && (
            <span title={t.conversation.count({ n: c.count })} className="shrink-0 rounded-full bg-zinc-200 px-1.5 text-xs text-zinc-700 dark:bg-zinc-700 dark:text-zinc-200">
              <span aria-hidden>{c.count}</span>
              <span className="sr-only">{t.conversation.count({ n: c.count })}</span>
            </span>
          )}
          {m.flagged && (
            <span role="img" aria-label={t.list.flagged} className="text-amber-500">
              ★
            </span>
          )}
          {m.hasAttachments && <Paperclip />}
          <time
            dateTime={m.receivedAt}
            title={fullDateTime(m.receivedAt)}
            className="shrink-0 text-xs text-zinc-500"
          >
            {shortDate(m.receivedAt)}
          </time>
        </div>
        <div className="flex items-baseline gap-3">
          <p className={`min-w-0 flex-1 truncate ${weight || "text-zinc-600 dark:text-zinc-400"}`}>
            {m.subject || t.noSubject}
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
      aria-label={t.list.hasAttachments}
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
