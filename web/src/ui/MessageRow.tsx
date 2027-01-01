import { t } from "../i18n";
import { AccountMark } from "./AccountMark";
import { Dot } from "./Dot";
import { Icon } from "./Icon";
import { TagLabels, type TagLook } from "./TagLabels";

type Props = {
  /** The sender, or everyone in a conversation. */
  from: string;
  /** The address, shown on hover. */
  address?: string;
  subject: string;
  preview: string;
  /** As it is shown, the whole date on hover, and for machines. */
  time: string;
  fullTime?: string;
  dateTime?: string;
  unread?: boolean;
  starred?: boolean;
  attachment?: boolean;
  /** Two of them show, and how many more there are. */
  tags?: TagLook[];
  /** How many messages the conversation has. */
  messages?: number;
  /** Only in views of several accounts. */
  account?: { name: string; initials: string; symbol?: string; picture?: string; color: string };
  /** The folder, in views where messages are from several. */
  folder?: string;
  current?: boolean;
  onOpen: () => void;
  /**
   * For selecting several. The box takes the place of the dot when the mouse is there, or always once some are selected.
   * Then all of the row selects on phones, and more of its beginning on computers.
   */
  check?: { checked: boolean; always: boolean; label: string; onChange: (range: boolean) => void };
  /** In a list, Tab leads to one row only, and the arrow keys to the others. */
  tabStop?: boolean;
};

/** The height of a row with the space below it, in rem. */
export const rowHeight = { computer: 4.75, phone: 5.1875 };

/** A message or a conversation in the list: 74 px high on computers, 83 on phones. */
export function MessageRow({ from, address, subject, preview, time, fullTime, dateTime, unread = false, starred = false, attachment = false, tags = [], messages = 1, account, folder, current = false, onOpen, check, tabStop = true }: Props) {
  const weight = unread ? "font-bold" : "";
  const boxShown = check && (check.checked || check.always);
  return (
    <div
      className={`group relative flex h-18.5 rounded-row max-md:h-[5.1875rem] max-md:rounded-none max-md:border-b max-md:border-line-soft ${
        current ? "bg-selected/80" : check?.checked ? "bg-selected/50" : "hover:bg-selected/40"
      }`}
    >
      <button
        type="button"
        aria-current={current ? "true" : undefined}
        tabIndex={tabStop ? undefined : -1}
        onClick={onOpen}
        className="flex min-w-0 flex-1 flex-col justify-center rounded-row pr-2.5 pl-6.5 text-left focus-visible:-outline-offset-2 max-md:pr-4 max-md:pl-7.5"
      >
        <span className="flex w-full items-center gap-2 text-14 leading-[19px] max-md:text-15 max-md:leading-[21px]">
          {unread && <span className="sr-only">{t.list.unread}</span>}
          <span className={`min-w-0 truncate ${weight}`} title={address}>
            {from}
          </span>
          {messages > 1 && (
            <span title={t.conversation.count({ n: messages })} className="shrink-0 rounded-full bg-text/10 px-1.5 text-12 leading-4.5">
              <span aria-hidden>{messages}</span>
              <span className="sr-only">{t.conversation.count({ n: messages })}</span>
            </span>
          )}
          {account && <AccountMark {...account} className="ml-auto" />}
          <time dateTime={dateTime} title={fullTime} className={`shrink-0 text-12 text-muted ${account ? "" : "ml-auto"}`}>
            {time}
          </time>
        </span>
        <span className={`block w-full truncate text-14 leading-[19px] max-md:leading-5 ${weight}`}>{subject}</span>
        {/* As high without a preview, which may come later. */}
        <span className="flex h-4.75 w-full items-center gap-1.5 text-13 leading-[19px] text-muted">
          <span className="min-w-0 flex-1 truncate">{preview}</span>
          {tags.length > 0 && <TagLabels tags={tags} more={t.tags.more({ n: tags.length - 2 })} />}
          {folder && <span className="max-w-28 shrink-0 truncate text-12">{folder}</span>}
          {/* Always as wide as both, so that the symbols of all rows are below each other. */}
          <span className="ml-0.5 flex w-8.5 shrink-0 items-center justify-between">
            {attachment && <Icon name="attachment" size={14} label={t.list.hasAttachments} />}
            {starred && <Icon name="starred" size={14} filled label={t.list.flagged} className="ml-auto text-folder-starred" />}
          </span>
        </span>
      </button>
      {unread && <Dot className={`pointer-events-none absolute top-[17px] left-2 max-md:top-[19px] max-md:left-3 ${check ? (boxShown ? "hidden" : "group-hover:hidden group-has-[input:focus-visible]:hidden") : ""}`} />}
      {check && (
        <label
          className={`absolute inset-y-0 left-0 flex cursor-pointer items-start pt-3.5 pl-1.25 max-md:pl-1.75 ${
            check.always ? "w-11 max-md:w-full" : "w-6.5 max-md:w-7.5"
          } ${boxShown ? "" : "opacity-0 group-hover:opacity-100 has-focus-visible:opacity-100"}`}
        >
          <input
            type="checkbox"
            aria-label={check.label}
            checked={check.checked}
            tabIndex={tabStop ? undefined : -1}
            onChange={(e) => check.onChange((e.nativeEvent as MouseEvent).shiftKey)}
            className="size-4"
          />
        </label>
      )}
    </div>
  );
}

/** Where a message will be, once it is loaded. */
export const EmptyRow = () => (
  <div className="flex h-18.5 flex-col justify-center gap-2.5 pr-2.5 pl-6.5 max-md:h-[5.1875rem] max-md:border-b max-md:border-line-soft max-md:pr-4 max-md:pl-7.5">
    <span className="h-2.5 w-2/5 rounded-full bg-line" />
    <span className="h-2.5 w-4/5 rounded-full bg-line-soft" />
  </div>
);
