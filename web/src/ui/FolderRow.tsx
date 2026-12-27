import type { CSSProperties, ReactNode } from "react";
import { t } from "../i18n";
import { Count } from "./Count";
import { Dot } from "./Dot";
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
  /** Whether what is below it is shown. Without onToggle, there is no arrow. */
  open?: boolean;
  onToggle?: () => void;
  /** How deep it is in the tree: 1 for an account below a kind, or a folder in another. */
  depth?: number;
  /** After the name, such as the lock of what is read-only. */
  children?: ReactNode;
  /** At the end: a menu, or null for its room where the rows next to it have one. With a mouse, it shows when the row is pointed at. */
  menu?: ReactNode;
};

/** A folder, or a kind of folder with an arrow that opens it per account.
 *  On computers, the field behind the chosen one is 4 px less high than the row. */
export function FolderRow({ name, icon, tone = "folder", color, count = 0, countLabel = "", countKind = "strong", current = false, onSelect, open = false, onToggle, depth = 0, children, menu }: Props) {
  // With an arrow, it is in front of that, so that all arrows are below each other. A mouse finds it in the place of the number.
  const both = !!onToggle && menu !== undefined;
  const room = (
    <div className={`-ml-1 w-11 shrink-0 font-normal max-md:w-12 ${both ? "[@media(hover:hover)]:absolute [@media(hover:hover)]:right-9" : ""} [@media(hover:hover)]:opacity-0 [@media(hover:hover)]:group-hover/row:opacity-100 [@media(hover:hover)]:focus-within:opacity-100 [@media(hover:hover)]:has-[[role=menu]]:opacity-100`}>
      {menu}
    </div>
  );
  return (
    <div
      className={`group/row relative isolate flex h-11 has-[[role=menu]]:z-10 items-center before:absolute before:inset-x-0 before:inset-y-0.5 before:-z-1 before:rounded-row max-md:h-12 max-md:before:inset-y-0 ${
        current ? "font-semibold text-accent-text before:bg-selected" : `${tone === "plain" ? "text-icon" : "text-text"} hover:before:bg-selected/50`
      }`}
    >
      <button
        type="button"
        aria-current={current ? "page" : undefined}
        onClick={onSelect}
        className={`flex h-full min-w-0 flex-1 items-center rounded-row gap-2.5 text-left text-14 max-md:gap-3 max-md:text-15 ${onToggle || menu !== undefined ? "" : "pr-2.5"} ${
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
          <Count kind={countKind} label={countLabel} className={`ml-auto ${both ? "[@media(hover:hover)]:group-hover/row:opacity-0 [@media(hover:hover)]:group-has-[[aria-haspopup]:focus-visible]/row:opacity-0 [@media(hover:hover)]:group-has-[[role=menu]]/row:opacity-0" : ""}`}>
            {count}
          </Count>
        )}
      </button>
      {both && room}
      {onToggle && (
        <button
          type="button"
          aria-expanded={open}
          aria-label={t.blocks.perAccount({ name })}
          onClick={onToggle}
          className="-ml-2 flex h-full w-11 shrink-0 items-center justify-center rounded-row pl-2 max-md:w-12"
        >
          <Icon name={open ? "chevronDown" : "chevronRight"} size={16} />
        </button>
      )}
      {!onToggle && menu !== undefined && room}
    </div>
  );
}
