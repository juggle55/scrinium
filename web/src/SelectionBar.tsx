import type { Target } from "./actions";
import { t } from "./i18n";
import { Icon } from "./ui/Icon";
import type { IconName } from "./ui/icons.ts";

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
    <div className="flex h-11 shrink-0 items-center gap-1 border-b border-line pr-2 pl-4 text-14">
      <label className="flex min-w-0 flex-1 items-center gap-3 text-muted">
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
                icon="move"
                disabled={!sameAccount(chosen)}
                onClick={() => does.move(chosen)}
              />
            </>
          )}
          {seenChangeable && (
            <IconButton
              label={`${chosen.some((m) => !m.seen) ? t.list.markAsRead : t.list.markAsUnread} (u)`}
              icon="envelope"
              onClick={() => does.toggleSeen(chosen)}
            />
          )}
          {changeable && (
            <IconButton
              label={`${chosen.some((m) => !m.flagged) ? t.list.flag : t.list.unflag} (s)`}
              icon="starred"
              onClick={() => does.toggleFlag(chosen)}
            />
          )}
        </div>
      )}
    </div>
  );
}

function IconButton({
  label,
  icon,
  disabled,
  onClick,
}: {
  label: string;
  icon: IconName;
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
      className="rounded-control p-2 hover:bg-selected/50 disabled:opacity-40"
    >
      <Icon name={icon} size={18} />
    </button>
  );
}
