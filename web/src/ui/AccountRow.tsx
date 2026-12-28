import type { ReactNode } from "react";
import { useScreen } from "../screen";
import { Avatar } from "./Avatar";
import { Count } from "./Count";
import { Icon } from "./Icon";
import { AlertMark } from "./RailItem";

type Props = {
  name: string;
  /** Shown on hover: the name and the address. */
  title: string;
  /** In the round button, on the colour. */
  initials: string;
  color: string;
  /** Belongs to someone else. */
  shared?: boolean;
  /** Nothing is loaded for it at the moment. */
  faint?: boolean;
  /** Something is wrong. What it is belongs below the row. */
  alert?: boolean;
  count?: number;
  countLabel?: string;
  /** What is chosen is in it, and does not show because it is closed. */
  current?: boolean;
  /** Without it, the name cannot be chosen. */
  onSelect?: () => void;
  open: boolean;
  onToggle: () => void;
  /** What the arrow is called. */
  toggleLabel: string;
  /** After the name, such as the lock of what is read-only. */
  children?: ReactNode;
};

/** An account or a share in the column: an arrow that opens what is in it, its round button, and its name. */
export function AccountRow({ name, title, initials, color, shared, faint, alert, count = 0, countLabel = "", current = false, onSelect, open, onToggle, toggleLabel, children }: Props) {
  const size = useScreen() === "phone" ? 32 : 28;
  return (
    <div
      className={`relative isolate flex h-11 items-center before:absolute before:inset-x-0 before:inset-y-0.5 before:-z-1 before:rounded-row max-md:h-12 max-md:before:inset-y-0 ${
        current ? "text-accent-text before:bg-selected" : "text-text hover:before:bg-selected/50"
      }`}
    >
      <button type="button" aria-expanded={open} aria-label={toggleLabel} title={toggleLabel} onClick={onToggle} className="-mr-2.5 flex h-full w-11 shrink-0 items-center rounded-row pl-2.5 max-md:w-12">
        <Icon name={open ? "chevronDown" : "chevronRight"} size={16} />
      </button>
      <button
        type="button"
        aria-current={current ? "page" : undefined}
        disabled={!onSelect}
        onClick={onSelect}
        title={title}
        className="flex h-full min-w-0 flex-1 items-center gap-2.5 rounded-row pr-2.5 text-left text-14 font-semibold max-md:gap-3 max-md:text-15"
      >
        <span className="relative flex shrink-0 [--around:var(--surface-side)]">
          <Avatar initials={initials} color={color} size={size} shared={shared} className={faint ? "opacity-50" : ""} />
          {alert && <AlertMark />}
        </span>
        <span className="truncate">{name}</span>
        {children}
        {count > 0 && (
          <Count kind="strong" label={countLabel} className="ml-auto [@media(hover:none)]:mr-8.5">
            {count}
          </Count>
        )}
      </button>
    </div>
  );
}
