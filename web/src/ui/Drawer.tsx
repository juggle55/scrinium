import { useEffect, useRef, type ReactNode } from "react";
import { t } from "../i18n";
import type { Dropping } from "./dropping.ts";
import { IconButton } from "./IconButton";

type Props = {
  label: string;
  onClose: () => void;
  children: ReactNode;
  /** The width. */
  className?: string;
};

/**
 * Slides over the page from the left. A modal dialog, so the browser keeps the focus
 * inside and handles Escape. A click next to it closes it, too. It is open as long as
 * it is mounted.
 */
export function Drawer({ label, onClose, children, className = "w-79 max-w-[85vw]" }: Props) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const dialog = ref.current!;
    dialog.showModal();
    // Not on the first button, which may be that of the user.
    dialog.querySelector<HTMLElement>("[data-close]")?.focus();
    return () => dialog.close();
  }, []);
  return (
    <dialog
      ref={ref}
      aria-label={label}
      onCancel={(e) => {
        e.preventDefault(); // React removes it
        onClose();
      }}
      // Some browsers do not ask before they close it.
      onClose={() => !ref.current?.open && onClose()}
      onClick={(e) => e.target === ref.current && onClose()}
      className={`m-0 h-full max-h-none bg-surface-side p-0 text-text shadow-float backdrop:bg-shade/45 ${className}`}
    >
      <div data-drawer className="flex h-full flex-col [--around:var(--surface-side)]">
        {children}
      </div>
    </dialog>
  );
}

type ContentProps = {
  /** A title, or on phones the button of the user. */
  head: ReactNode;
  /** What the list is, for screen readers. */
  label: string;
  onClose: () => void;
  /** What is always in view at the end, such as the settings. */
  foot?: ReactNode;
  /** What happens while something is dragged over the list. */
  drop?: Dropping;
  children: ReactNode;
};

/** What is in the drawer: who is logged in or a title, then the folders, then the foot. */
export function DrawerContent({ head, label, onClose, foot, drop, children }: ContentProps) {
  return (
    <>
      <div className="mt-1.5 flex h-15 shrink-0 items-center justify-between gap-2 pr-3.5 pl-4">
        {typeof head === "string" ? <span className="text-18 font-bold">{head}</span> : head}
        <IconButton data-close icon="close" label={t.blocks.close} onClick={onClose} />
      </div>
      <nav {...drop} aria-label={label} className="min-h-0 flex-1 overflow-y-auto px-2.5 py-2">
        {children}
      </nav>
      {foot && <div className="mx-2.5 shrink-0 border-t border-line py-1.5">{foot}</div>}
    </>
  );
}
