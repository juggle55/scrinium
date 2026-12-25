import type { Account, Mailbox } from "./api";
import { peopleText, type Entry } from "./conversations.ts";
import { folderLabel } from "./folders";
import { fullDateTime, shortDate } from "./format";
import { t } from "./i18n";
import { useShades } from "./themes";
import { Icon } from "./ui/Icon";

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
  const shades = useShades();
  const c = m.conversation;
  const weight = m.seen ? "" : "font-semibold";
  return (
    <div
      className={`flex h-full w-full items-center border-b border-line-soft ${
        selected || checked ? "bg-selected" : "hover:bg-selected/50"
      }`}
    >
      <span
        className="h-full w-1 shrink-0"
        style={{ backgroundColor: account && shades(account.color).dot }}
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
        className="h-full min-w-0 flex-1 pr-4 text-left text-14"
      >
        <div className="flex items-baseline gap-3">
          <span className={`min-w-0 flex-1 truncate ${weight}`} title={m.fromAddr}>
            {!m.seen && <span className="sr-only">{t.list.unread}</span>}
            {(c && c.count > 1 && peopleText(c.people, t.conversation.me)) || m.fromName || m.fromAddr || t.list.noSender}
          </span>
          {c && c.count > 1 && (
            <span title={t.conversation.count({ n: c.count })} className="shrink-0 rounded-full bg-text/10 px-1.5 text-12 text-text">
              <span aria-hidden>{c.count}</span>
              <span className="sr-only">{t.conversation.count({ n: c.count })}</span>
            </span>
          )}
          {m.flagged && (
            <Icon name="starred" size={14} filled label={t.list.flagged} className="self-center text-folder-starred" />
          )}
          {m.hasAttachments && <Icon name="attachment" size={14} label={t.list.hasAttachments} className="self-center text-muted" />}
          <time
            dateTime={m.receivedAt}
            title={fullDateTime(m.receivedAt)}
            className="shrink-0 text-12 text-muted"
          >
            {shortDate(m.receivedAt)}
          </time>
        </div>
        <div className="flex items-baseline gap-3">
          <p className={`min-w-0 flex-1 truncate ${weight || "text-muted"}`}>
            {m.subject || t.noSubject}
          </p>
          {folder && <span className="max-w-28 shrink-0 truncate text-12 text-muted">{folderLabel(folder)}</span>}
        </div>
      </button>
    </div>
  );
}
