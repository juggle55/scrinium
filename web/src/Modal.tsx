import { useEffect, useRef, type ReactNode } from "react";
import { closeDialog } from "./actions";
import { t } from "./i18n";
import { secondaryButton } from "./ui";

/** A window on top of the page. Escape and a click next to it close it. */
export function Modal({ title, children }: { title: string; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    if (!ref.current?.open) {
      ref.current?.showModal();
    }
  }, []);
  return (
    <dialog
      ref={ref}
      aria-label={title}
      onCancel={(e) => {
        e.preventDefault(); // React removes it
        closeDialog();
      }}
      onClick={(e) => e.target === ref.current && closeDialog()}
      className="m-auto w-full max-w-[min(28rem,calc(100%-2rem))] rounded-lg bg-white p-0 text-zinc-900 shadow-xl backdrop:bg-black/40 dark:bg-zinc-900 dark:text-zinc-100"
    >
      <div className="space-y-4 p-5">
        <h2 className="font-semibold">{title}</h2>
        {children}
      </div>
    </dialog>
  );
}

export function Buttons({ close = t.cancel, children }: { close?: string; children?: ReactNode }) {
  return (
    <div className="flex justify-end gap-2">
      <button type="button" onClick={closeDialog} className={secondaryButton}>
        {close}
      </button>
      {children}
    </div>
  );
}
