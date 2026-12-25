import type { ReactNode } from "react";
import { t } from "./i18n";
import { Button } from "./ui/Button";
import { errorText } from "./ui/classes";
import { Icon } from "./ui/Icon";

// Small components that several pages use.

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
      <span className="basis-full">
        {children}
        {removal.error && ` ${t.removalFailed({ reason: removal.error.message })}`}
      </span>
      <Button kind="danger" disabled={removal.isPending} onClick={() => removal.mutate()}>
        {button}
      </Button>
      <Button onClick={onKeep}>{t.keep}</Button>
    </div>
  );
}
