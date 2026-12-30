import { useEffect, useRef, type ReactNode } from "react";
import { cancelDialog } from "./actions";
import { t } from "./i18n";
import { Button } from "./ui/Button";

/** A window on top of the page. Escape and a click next to it close it, or only Escape if it stays. */
export function Modal({ title, stays = false, children }: { title: string; stays?: boolean; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const dialog = ref.current!;
    dialog.showModal();
    return () => dialog.close(); // gives the focus back to where it was
  }, []);
  return (
    <dialog
      ref={ref}
      aria-label={title}
      onCancel={(e) => {
        e.preventDefault(); // React removes it
        cancelDialog();
      }}
      onClick={(e) => !stays && e.target === ref.current && cancelDialog()}
      className="m-auto w-full max-w-[min(28rem,calc(100%-2rem))] rounded-card bg-surface-raised p-0 text-text shadow-float backdrop:bg-shade/45"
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
    <div className="flex flex-wrap justify-end gap-2">
      <Button onClick={cancelDialog}>{close}</Button>
      {children}
    </div>
  );
}
