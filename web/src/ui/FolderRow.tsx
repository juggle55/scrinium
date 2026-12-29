import type { CSSProperties, ReactNode } from "react";
import { Count } from "./Count";
import { Dot } from "./Dot";
import { overRow, type Dropping } from "./dropping.ts";
import { Icon } from "./Icon";
import type { IconName } from "./icons.ts";
import { tones, type Tone } from "./tones.ts";

type Props = {
  name: string;
  /** What is in front: an icon, or the dot of an account. */
  icon?: IconName;
  /** "plain" for what is no folder, such as the settings. */
  tone?: Tone;
  color?: string;
  count?: number;
  /** For screen readers: "12 unread". */
  countLabel?: string;
  countKind?: "badge" | "strong" | "quiet";
  current?: boolean;
  onSelect: () => void;
  /** How deep it is in the tree. */
  depth?: number;
  /** After the name, such as the lock of what is read-only. */
  children?: ReactNode;
  /** At the end: a menu, or null for its room where the rows next to it have one. With a mouse, it shows when the row is pointed at. */
  menu?: ReactNode;
  /** If something can be dropped on it. */
  drop?: Dropping;
};

/** A folder, or something else that can be chosen in the column.
 *  On computers, the field behind the chosen one is 4 px less high than the row. */
export function FolderRow({ name, icon, tone = "folder", color, count = 0, countLabel = "", countKind = "strong", current = false, onSelect, depth = 0, children, menu, drop: { over, ...onDrag } = {} }: Props) {
  // A mouse finds the menu in the place of the number. For fingers, both are there, and so is its room in the rows without one.
  return (
    <div
      {...onDrag}
      data-over={over || undefined}
      className={`group/row relative isolate flex h-11 has-[[role=menu]]:z-10 items-center before:absolute before:inset-x-0 before:inset-y-0.5 before:-z-1 before:rounded-row max-md:h-12 max-md:before:inset-y-0 ${
        current ? "font-semibold text-accent-text before:bg-selected" : `${tone === "plain" ? "text-icon" : "text-text"} hover:before:bg-selected/50`
      } ${over ? overRow : ""}`}
    >
      <button
        type="button"
        aria-current={current ? "page" : undefined}
        onClick={onSelect}
        className={`flex h-full min-w-0 flex-1 items-center rounded-row gap-2.5 text-left text-14 max-md:gap-3 max-md:text-15 ${menu === undefined ? "pr-2.5" : "[@media(hover:hover)]:pr-2.5"} ${
          icon ? "pl-[calc(0.625rem+var(--depth)*1.25rem)] max-md:pl-[calc(0.75rem+var(--depth)*1.25rem)]" : "pl-[calc(1.25rem+var(--depth)*1.25rem)] max-md:pl-[calc(1.625rem+var(--depth)*1.25rem)]"
        }`}
        style={{ "--depth": depth } as CSSProperties}
      >
        {icon ? <Icon name={icon} className={tones[tone]} /> : color !== undefined && <Dot color={color} size={10} />}
        <span className="truncate" title={name}>
          {name}
        </span>
        {children}
        {count > 0 && (
          <Count
            kind={countKind}
            label={countLabel}
            className={`ml-auto ${menu ? "[@media(hover:hover)]:group-hover/row:opacity-0 [@media(hover:hover)]:group-has-[[aria-haspopup]:focus-visible]/row:opacity-0 [@media(hover:hover)]:group-has-[[role=menu]]/row:opacity-0" : ""}`}
          >
            {count}
          </Count>
        )}
      </button>
      {menu !== undefined && (
        <div className="-ml-1 w-11 shrink-0 font-normal max-md:w-12 [@media(hover:hover)]:absolute [@media(hover:hover)]:right-0 [@media(hover:hover)]:opacity-0 [@media(hover:hover)]:group-hover/row:opacity-100 [@media(hover:hover)]:focus-within:opacity-100 [@media(hover:hover)]:has-[[role=menu]]:opacity-100 [@media(hover:hover)]:empty:hidden">
          {menu}
        </div>
      )}
    </div>
  );
}
