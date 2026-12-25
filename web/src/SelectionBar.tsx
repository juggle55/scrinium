import type { Target } from "./actions";
import { t } from "./i18n";
import { Icon } from "./parts";

/** What can be done with messages, one or many. */
export type MessageActions = Record<"archive" | "remove" | "move" | "toggleSeen" | "toggleFlag", (list: Target[]) => void>;

export const sameAccount = (list: Target[]) => list.every((m) => m.accountId === list[0].accountId);

type Props = {
  /** What the actions concern. */
  chosen: Target[];
  /** How many lines are selected. */
  count: number;
  /** How many messages are loaded, and whether there are more. */
  loaded: number;
  more: boolean;
  onToggleAll: () => void;
  does: MessageActions;
  /** Whether something can change, apart from what is read. */
  changeable: boolean;
  /** Whether they can be marked as read or unread. */
  seenChangeable: boolean;
};

/** Above the list: selects all messages, and changes the selected ones. */
export default function SelectionBar({ chosen, count, loaded, more, onToggleAll, does, changeable, seenChangeable }: Props) {
  return (
    <div className="flex h-11 shrink-0 items-center gap-1 border-b border-zinc-200 pr-2 pl-4 text-sm dark:border-zinc-800">
      <label className="flex min-w-0 flex-1 items-center gap-3 text-zinc-500">
        <input
          type="checkbox"
          checked={count > 0 && count === loaded}
          ref={(box) => {
            if (box) {
              box.indeterminate = count > 0 && count < loaded;
            }
          }}
          onChange={onToggleAll}
        />
        <span className="truncate">
          {count > 0 ? t.list.selected({ n: count }) : more ? t.list.selectLoaded : t.list.selectAll}
        </span>
      </label>
      {chosen.length > 0 && (
        <div role="toolbar" aria-label={t.list.selectedMessages} className="flex shrink-0">
          {changeable && (
            <>
              <IconButton label={`${t.archive} (e)`} icon="archive" onClick={() => does.archive(chosen)} />
              <IconButton label={`${t.delete} (#)`} icon="trash" onClick={() => does.remove(chosen)} />
              <IconButton
                label={sameAccount(chosen) ? t.move : t.list.moveOneAccount}
                icon="folder"
                disabled={!sameAccount(chosen)}
                onClick={() => does.move(chosen)}
              />
            </>
          )}
          {seenChangeable && (
            <IconButton
              label={`${chosen.some((m) => !m.seen) ? t.list.markAsRead : t.list.markAsUnread} (u)`}
              icon="mail"
              onClick={() => does.toggleSeen(chosen)}
            />
          )}
          {changeable && (
            <IconButton
              label={`${chosen.some((m) => !m.flagged) ? t.list.flag : t.list.unflag} (s)`}
              icon="star"
              onClick={() => does.toggleFlag(chosen)}
            />
          )}
        </div>
      )}
    </div>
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
      <Icon path={icons[icon]} strokeWidth={1.8} className="h-4.5 w-4.5" />
    </button>
  );
}
