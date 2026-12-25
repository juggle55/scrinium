import type { ReactNode } from "react";
import { t } from "./i18n";
import { errorText, secondaryButton } from "./ui/classes";
import { Icon } from "./ui/Icon";

// Small components that several pages use.

export function Labelled({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="block text-14 font-medium">
      {label}
      {children}
    </label>
  );
}

/** A text with code between `backquotes`. */
export const Marked = ({ text }: { text: string }) =>
  text.split("`").map((part, i) => (i % 2 ? <code key={i}>{part}</code> : part));

/** Says next to something that it did not work. */
export function Failure({ className = "", children }: { className?: string; children: ReactNode }) {
  return (
    <p role="alert" className={`text-14 ${errorText} ${className}`}>
      {children}
    </p>
  );
}

/** For what can only be read. */
export const Lock = ({ label }: { label: string }) => (
  <span title={label} className="shrink-0 text-muted">
    <Icon name="lock" size={14} label={label} />
  </span>
);

type ConfirmProps = {
  /** What the button says that removes it. */
  button: string;
  removal: { mutate: () => void; isPending: boolean; error: Error | null };
  onKeep: () => void;
  /** The question, and what removing means. */
  children: ReactNode;
};

/** Asks inside of a box whether to remove what it shows. */
export function ConfirmRemoval({ button, removal, onKeep, children }: ConfirmProps) {
  return (
    <div role="alert" className="mt-3 flex flex-wrap items-center gap-2 text-14">
      <span className="flex-1 max-md:basis-full">
        {children}
        {removal.error && ` ${t.removalFailed({ reason: removal.error.message })}`}
      </span>
      <button
        type="button"
        disabled={removal.isPending}
        onClick={() => removal.mutate()}
        className="rounded-control bg-danger px-3 py-2 font-medium text-on-danger disabled:opacity-60"
      >
        {button}
      </button>
      <button type="button" onClick={onKeep} className={secondaryButton}>
        {t.keep}
      </button>
    </div>
  );
}
