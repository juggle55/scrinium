import type { Target } from "./actions";
import { t } from "./i18n";
import { IconButton } from "./ui/IconButton";
import { Menu, type MenuItem } from "./ui/Menu";

/** What can be done with messages, one or many. */
export type MessageActions = Record<"archive" | "putAway" | "junk" | "remove" | "move" | "tag" | "toggleSeen" | "toggleFlag", (list: Target[]) => void>;

/** What is possible with them. */
export type Offered = {
  /** Whether something can change, apart from what is read. */
  changeable: boolean;
  /** Whether they can be marked as read or unread. */
  seenChangeable: boolean;
  /** Whether all are in the junk folder, so that the same button takes them out of it. */
  isJunk: boolean;
  /** Whether they can be put away until later, or get another time. */
  canPutAway: boolean;
};

/** Puts messages away until a time. */
export const putAwayItem = () => ({ label: t.putAway.menu, icon: "outbox", shortcut: "z" }) as const;

/** Asks which tags messages should have. */
export const tagItem = () => ({ label: t.tags.menu, icon: "tag", shortcut: "t" }) as const;

/** Moves messages into the junk folder, or out of it. */
export const junkItem = (isJunk: boolean) =>
  isJunk ? ({ label: t.message.notJunk, icon: "inbox", tone: "inbox", shortcut: "!" } as const) : ({ label: t.message.junk, icon: "junk", tone: "junk", shortcut: "!" } as const);

export const sameAccount = (list: Target[]) => list.every((m) => m.accountId === list[0].accountId);

type Props = Offered & {
  /** What the actions concern. */
  chosen: Target[];
  /** How many lines are selected. */
  count: number;
  /** How many messages are loaded, and whether there are more. */
  loaded: number;
  more: boolean;
  onToggleAll: () => void;
  onEnd: () => void;
  does: MessageActions;
};

/** In place of the filters while messages are selected: selects all, and changes the selected ones. */
export default function SelectionBar({ chosen, count, loaded, more, onToggleAll, onEnd, does, changeable, seenChangeable, isJunk, canPutAway }: Props) {
  const unread = chosen.some((m) => !m.seen);
  const seen: MenuItem = { label: unread ? t.list.markAsRead : t.list.markAsUnread, icon: "envelope", shortcut: "u", onSelect: () => does.toggleSeen(chosen) };
  const items: MenuItem[] = [
    ...(seenChangeable ? [seen] : []),
    ...(changeable
      ? [
          { label: chosen.some((m) => !m.flagged) ? t.list.flag : t.list.unflag, icon: "starred", tone: "starred", shortcut: "s", onSelect: () => does.toggleFlag(chosen) } satisfies MenuItem,
          { label: sameAccount(chosen) ? t.move : t.list.moveOneAccount, icon: "move", shortcut: "v", disabled: !sameAccount(chosen), onSelect: () => does.move(chosen) } satisfies MenuItem,
          { ...tagItem(), onSelect: () => does.tag(chosen) } satisfies MenuItem,
        ]
      : []),
    ...(canPutAway ? [{ ...putAwayItem(), onSelect: () => does.putAway(chosen) } satisfies MenuItem] : []),
    ...(changeable ? [{ ...junkItem(isJunk), onSelect: () => does.junk(chosen) } satisfies MenuItem] : []),
  ];
  return (
    <div className="@container flex h-13 shrink-0 items-center gap-1 pr-2.5 pl-1.5">
      <IconButton icon="close" label={t.list.endSelection} iconSize={16} onClick={onEnd} />
      <label className="flex h-full min-w-0 flex-1 items-center gap-2.5 text-13">
        <input
          type="checkbox"
          className="size-4 shrink-0"
          checked={count > 0 && count === loaded}
          ref={(box) => {
            if (box) {
              box.indeterminate = count > 0 && count < loaded;
            }
          }}
          onChange={onToggleAll}
        />
        <span className="truncate">{count > 0 ? t.list.selected({ n: count }) : more ? t.list.selectLoaded : t.list.selectAll}</span>
      </label>
      {chosen.length > 0 && (
        <div role="toolbar" aria-label={t.list.selectedMessages} className="flex shrink-0">
          {changeable && (
            <>
              <IconButton label={t.archive} shortcut="e" icon="archive" tone="archive" onClick={() => does.archive(chosen)} />
              <IconButton label={t.delete} shortcut="#" icon="trash" tone="danger" onClick={() => does.remove(chosen)} />
            </>
          )}
          {seenChangeable && <IconButton label={seen.label} shortcut="u" icon="envelope" className="@max-[22rem]:hidden" onClick={seen.onSelect} />}
          {items.length > 0 && (
            <Menu items={items} label={t.blocks.more}>
              {(trigger) => <IconButton icon="more" label={t.blocks.more} {...trigger} />}
            </Menu>
          )}
        </div>
      )}
    </div>
  );
}
