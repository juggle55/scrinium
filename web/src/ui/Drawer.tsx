import { useEffect, useRef, type ReactNode } from "react";
import { t } from "../i18n";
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
  title: string;
  /** What the list is, for screen readers. */
  label: string;
  onClose: () => void;
  /** RailItems and RailLines, with inRow. */
  accounts?: ReactNode;
  /** What is always in view at the end, such as the settings. */
  foot?: ReactNode;
  children: ReactNode;
};

/** What is in the drawer: the accounts in a row on top, then the folders, then the foot. */
export function DrawerContent({ title, label, onClose, accounts, foot, children }: ContentProps) {
  return (
    <>
      <div className="mt-1.5 flex h-15 shrink-0 items-center justify-between pr-3.5 pl-4">
        <span className="text-18 font-bold">{title}</span>
        <IconButton icon="close" label={t.blocks.close} onClick={onClose} />
      </div>
      {accounts && <div className="mx-2.5 flex shrink-0 items-center gap-1 overflow-x-auto border-b border-line px-1 pt-0.5 pb-3">{accounts}</div>}
      <nav aria-label={label} className="min-h-0 flex-1 overflow-y-auto px-2.5 py-2">
        {children}
      </nav>
      {foot && <div className="mx-2.5 shrink-0 border-t border-line py-1.5">{foot}</div>}
    </>
  );
}
