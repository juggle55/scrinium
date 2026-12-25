import type { ReactNode } from "react";
import { t } from "./i18n";
import { errorText, secondaryButton } from "./ui";

// Small components that several pages use.

export function Labelled({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="block text-sm font-medium">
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
    <p role="alert" className={`text-sm ${errorText} ${className}`}>
      {children}
    </p>
  );
}

/** A drawing of lines, 24 units wide and high. The button around it needs a label. */
export function Icon({ path, strokeWidth = 2, className = "h-5 w-5" }: { path: string; strokeWidth?: number; className?: string }) {
  return (
    <svg
      aria-hidden
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={strokeWidth}
      strokeLinecap="round"
      strokeLinejoin="round"
      className={className}
    >
      <path d={path} />
    </svg>
  );
}

/** For what can only be read. */
export const Lock = ({ label }: { label: string }) => (
  <span role="img" aria-label={label} title={label} className="shrink-0 text-zinc-500">
    <Icon path="M6 11h12v9H6zM8.5 11V7.5a3.5 3.5 0 0 1 7 0V11" className="h-3.5 w-3.5" />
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
    <div role="alert" className="mt-3 flex flex-wrap items-center gap-2 text-sm">
      <span className="flex-1 max-md:basis-full">
        {children}
        {removal.error && ` ${t.removalFailed({ reason: removal.error.message })}`}
      </span>
      <button
        type="button"
        disabled={removal.isPending}
        onClick={() => removal.mutate()}
        className="rounded-md bg-red-700 px-3 py-2 font-medium text-white disabled:opacity-60"
      >
        {button}
      </button>
      <button type="button" onClick={onKeep} className={secondaryButton}>
        {t.keep}
      </button>
    </div>
  );
}
