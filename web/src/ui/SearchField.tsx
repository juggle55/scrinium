import type { ComponentProps } from "react";
import { Icon } from "./Icon";

type Props = Omit<ComponentProps<"input">, "type" | "size"> & {
  /** What is searched. Also shown in the empty field, unless there is a placeholder. */
  label: string;
  /** The key that leads here. The page has to listen for it, see shortcuts.ts. */
  shortcut?: string;
};

const box = "flex h-11 min-w-0 items-center gap-2.5 rounded-control border border-line-strong bg-surface-raised pr-3 pl-3.25 max-md:h-12";

const Key = ({ children }: { children: string }) => (
  <kbd aria-hidden className="rounded-[5px] border border-line-strong px-1.5 font-sans text-12 leading-4 text-muted max-md:hidden">
    {children}
  </kbd>
);

/** Looks like the field, and leads to the page that has it. */
export function SearchButton({ label, shortcut = "/", className = "", ...rest }: ComponentProps<"button"> & Pick<Props, "label" | "shortcut">) {
  return (
    <button type="button" aria-keyshortcuts={shortcut} className={`${box} text-14 text-muted ${className}`} {...rest}>
      <Icon name="search" size={18} />
      <span className="min-w-0 flex-1 truncate text-left">{label}</span>
      <Key>{shortcut}</Key>
    </button>
  );
}

/** A field to search or filter with. */
export function SearchField({ label, shortcut = "/", className = "", ...rest }: Props) {
  return (
    <label className={`${box} focus-within:outline-2 focus-within:outline-offset-1 focus-within:outline-focus ${className}`}>
      <Icon name="search" size={18} className="text-muted" />
      {/* 16 px on phones, because iOS zooms in on anything smaller. */}
      <input
        type="search"
        aria-label={label}
        aria-keyshortcuts={shortcut}
        placeholder={label}
        className="h-full min-w-0 flex-1 bg-transparent text-14 outline-none max-md:text-16 [&::-webkit-search-cancel-button]:hidden"
        {...rest}
      />
      {shortcut && <Key>{shortcut}</Key>}
    </label>
  );
}
