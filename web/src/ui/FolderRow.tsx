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
};

/** A folder, or a kind of folder with an arrow that opens it per account. */
export function FolderRow({ name, icon, tone = "folder", color, count = 0, countLabel = "", countKind = "strong", current = false, onSelect, open = false, onToggle, depth = 0, children }: Props) {
  return (
    <div
      className={`flex items-center rounded-row ${depth > 0 ? "h-9" : "h-10"} max-md:h-12 ${
        current ? "bg-selected font-semibold text-accent-text" : `${tone === "plain" ? "text-icon" : "text-text"} hover:bg-selected/50`
      }`}
    >
      <button
        type="button"
        aria-current={current ? "page" : undefined}
        onClick={onSelect}
        className={`flex h-full min-w-0 flex-1 items-center rounded-row gap-2.5 text-left text-14 max-md:gap-3 max-md:text-15 ${onToggle ? "" : "pr-2.5"} ${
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
          <Count kind={countKind} label={countLabel} className="ml-auto">
            {count}
          </Count>
        )}
      </button>
      {onToggle && (
        <button
          type="button"
          aria-expanded={open}
          aria-label={t.blocks.perAccount({ name })}
          onClick={onToggle}
          className="flex h-full w-9 shrink-0 items-center justify-center rounded-row max-md:-ml-2 max-md:w-12 max-md:pl-2"
        >
          <Icon name={open ? "chevronDown" : "chevronRight"} size={16} />
        </button>
      )}
    </div>
  );
}
