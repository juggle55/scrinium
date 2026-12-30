import type { ReactNode } from "react";
import { useScreen } from "../screen";
import { Avatar } from "./Avatar";
import { Count } from "./Count";
import type { Dropping } from "./dropping.ts";
import { Icon } from "./Icon";
import type { IconName } from "./icons.ts";
import { AlertMark } from "./RailItem";

type Props = {
  name: string;
  /** Shown on hover: the name and the address. */
  title: string;
  /** In the round button, on the colour. */
  initials?: string;
  /** In place of them: the icon that the user has chosen for the account. */
  symbol?: string;
  /** The address of one, in place of both. */
  picture?: string;
  /** In place of the round button, for what is no account. */
  icon?: IconName;
  /** Without one, it follows from the name, as for people. */
  color?: string;
  /** Belongs to someone else. */
  shared?: boolean;
  /** Nothing is loaded for it at the moment. */
  faint?: boolean;
  /** Something is wrong. What it is belongs below the row. */
  alert?: boolean;
  count?: number;
  countLabel?: string;
  countKind?: "strong" | "quiet";
  /** What is chosen is in it, and does not show because it is closed. */
  current?: boolean;
  /** Where the name leads. Without it, all of the row opens and closes what is in it. */
  onSelect?: () => void;
  open: boolean;
  onToggle: () => void;
  /** What the arrow is called, if the name leads elsewhere. */
  toggleLabel?: string;
  /** At the end: a button that adds something. */
  action?: ReactNode;
  /** After the name, such as the lock of what is read-only. */
  children?: ReactNode;
  /** What happens while something is dragged over it. It takes nothing itself. */
  drop?: Dropping;
};

/** An account or a share in the column: an arrow that opens what is in it, its round button, and its name. */
export function AccountRow({ name, title, initials = "", symbol, picture, icon, color, shared, faint, alert, count = 0, countLabel = "", countKind = "strong", current = false, onSelect, open, onToggle, toggleLabel, action, children, drop }: Props) {
  const size = useScreen() === "phone" ? 32 : 28;
  const arrow = <Icon name={open ? "chevronDown" : "chevronRight"} size={16} />;
  return (
    <div
      {...drop}
      className={`relative isolate flex h-11 items-center before:absolute before:inset-x-0 before:inset-y-0.5 before:-z-1 before:rounded-row max-md:h-12 max-md:before:inset-y-0 ${
        current ? "text-accent-text before:bg-selected" : "text-text hover:before:bg-selected/50"
      }`}
    >
      {onSelect && (
        <button type="button" aria-expanded={open} aria-label={toggleLabel} title={toggleLabel} onClick={onToggle} className="-mr-2.5 flex h-full w-11 shrink-0 items-center rounded-row pl-2.5 max-md:w-12">
          {arrow}
        </button>
      )}
      <button
        type="button"
        aria-current={current ? "page" : undefined}
        aria-expanded={onSelect ? undefined : open}
        onClick={onSelect ?? onToggle}
        title={title}
        className={`flex h-full min-w-0 flex-1 items-center gap-2.5 rounded-row pr-2.5 text-left text-14 font-semibold max-md:gap-3 max-md:text-15 ${onSelect ? "" : "pl-2.5"}`}
      >
        {!onSelect && <span className="-mr-[2px] shrink-0 max-md:-mr-1">{arrow}</span>}
        {icon ? (
          <span className="flex shrink-0 items-center justify-center" style={{ width: size, height: size }}>
            <Icon name={icon} className="text-calendar" />
          </span>
        ) : (
          <span className="relative flex shrink-0 [--around:var(--surface-side)]">
            <Avatar initials={initials} symbol={symbol} picture={picture} name={name} color={color} size={size} shared={shared} className={faint ? "opacity-50" : ""} />
            {alert && <AlertMark />}
          </span>
        )}
        <span className="truncate">{name}</span>
        {children}
        {count > 0 && (
          <Count kind={countKind} label={countLabel} className={`ml-auto ${action === undefined ? "[@media(hover:none)]:mr-8.5" : ""}`}>
            {count}
          </Count>
        )}
      </button>
      {action}
    </div>
  );
}
