import { useEffect, useId, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { step } from "./focus.ts";
import { Icon } from "./Icon";
import type { IconName } from "./icons.ts";
import { tones, type Tone } from "./tones.ts";

export type MenuItem = {
  label: string;
  onSelect: () => void;
  icon?: IconName;
  tone?: Tone;
  /** In front of the name, instead of an icon: the dot of an account. */
  mark?: ReactNode;
  /** The key that does the same. */
  shortcut?: string;
  disabled?: boolean;
  /** Begins a new group, with a line above it. */
  group?: boolean;
};

/** What the button that opens the menu needs. */
export type MenuTrigger = {
  "aria-haspopup": "menu";
  "aria-expanded": boolean;
  "aria-controls": string | undefined;
  onClick: () => void;
};

type Props = {
  items: MenuItem[];
  /** The name of the menu. */
  label: string;
  /** The button. */
  children: (trigger: MenuTrigger) => ReactNode;
  /** Which edge of the button the menu is at. */
  align?: "left" | "right";
  /** Opens upwards, for bars at the bottom. */
  above?: boolean;
  /** For a narrow column, which would cut off a wider menu. */
  narrow?: boolean;
  /** As wide as what is around the button at least. */
  className?: string;
};

/**
 * A button with a menu. Arrow keys, Home, End and the first letter move in it.
 * Escape, Tab and a click elsewhere close it, and the focus goes back to the button.
 */
export function Menu({ items, label, children, align = "right", above = false, narrow = false, className = "" }: Props) {
  const [open, setOpen] = useState(false);
  const id = useId();
  const around = useRef<HTMLDivElement>(null);
  const list = useRef<HTMLDivElement>(null);

  const entries = () => [...(list.current?.querySelectorAll<HTMLElement>("[role=menuitem]:not(:disabled)") ?? [])];
  function close(refocus: boolean) {
    setOpen(false);
    if (refocus) {
      around.current?.querySelector<HTMLElement>("[aria-haspopup=menu]")?.focus();
    }
  }

  useEffect(() => {
    if (!open) {
      return;
    }
    entries()[0]?.focus();
    const outside = (e: PointerEvent) => !around.current?.contains(e.target as Node) && close(false);
    document.addEventListener("pointerdown", outside, true);
    return () => document.removeEventListener("pointerdown", outside, true);
  }, [open]);

  function onKeyDown(e: KeyboardEvent) {
    if (e.key === "Escape") {
      e.preventDefault(); // a dialog around it stays open
      e.stopPropagation();
      close(true);
      return;
    }
    if (e.key === "Tab") {
      close(false);
      return;
    }
    const all = entries();
    const at = all.indexOf(document.activeElement as HTMLElement);
    let next = step(e.key, at, all.length);
    if (next === undefined && e.key.length === 1 && e.key !== " " && !e.ctrlKey && !e.metaKey && !e.altKey) {
      const starts = (el: HTMLElement) => el.textContent?.trim().toLowerCase().startsWith(e.key.toLowerCase());
      next = [...all.keys()].map((i) => (at + 1 + i) % all.length).find((i) => starts(all[i]));
      e.stopPropagation(); // not a shortcut of the page
    }
    if (next !== undefined) {
      e.preventDefault();
      all[next].focus();
    }
  }

  return (
    <div ref={around} className={`relative flex ${className}`}>
      {children({ "aria-haspopup": "menu", "aria-expanded": open, "aria-controls": open ? id : undefined, onClick: () => setOpen(!open) })}
      {open && (
        <div
          ref={list}
          id={id}
          role="menu"
          aria-label={label}
          onKeyDown={onKeyDown}
          className={`absolute z-30 max-h-[min(24rem,70vh)] w-max min-w-48 ${narrow ? "max-w-58" : "max-w-72"} overflow-y-auto rounded-rail border border-line-strong bg-surface-raised p-1 text-14 text-text shadow-float max-md:text-15 ${
            align === "right" ? "right-0" : "left-0"
          } ${above ? "bottom-full mb-1" : "top-full mt-1"}`}
        >
          {items.map((item, i) => (
            <div key={i} role="none" className={item.group && i > 0 ? "mt-1 border-t border-line pt-1" : ""}>
              <button
                type="button"
                role="menuitem"
                tabIndex={-1}
                disabled={item.disabled}
                aria-keyshortcuts={item.shortcut}
                onClick={() => {
                  close(true);
                  item.onSelect();
                }}
                className="flex min-h-11 w-full items-center gap-3 rounded-row px-3 text-left hover:bg-selected/50 focus:bg-selected focus-visible:-outline-offset-2 disabled:opacity-50 max-md:min-h-12"
              >
                {item.mark ?? (item.icon ? <Icon name={item.icon} size={18} className={tones[item.tone ?? "plain"]} /> : items.some((i) => i.icon) && <span className="w-4.5 shrink-0" />)}
                <span className="min-w-0 flex-1 truncate">{item.label}</span>
                {item.shortcut && (
                  <kbd aria-hidden className="font-sans text-12 text-muted max-md:hidden">
                    {item.shortcut}
                  </kbd>
                )}
              </button>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
