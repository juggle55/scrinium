import type { ReactNode } from "react";
import { errorText } from "./ui/classes";
import { Icon } from "./ui/Icon";
import { IconButton } from "./ui/IconButton";

export type Fold = { open: boolean; onToggle: () => void };

type Props = {
  title: string;
  /** The title opens and closes the list. */
  fold: Fold;
  /** Missing for what others share. */
  create?: { label: string; run: () => void };
  /** Below the title, also while the list is closed. */
  note?: string;
  /** What shows while it is open. */
  children: ReactNode;
  /** What shows below it in any case. */
  below?: ReactNode;
};

/** Calendars, address books or lists of tasks in the column, below a title. */
export function FoldSection({ title, fold: { open, onToggle }, create, note, children, below }: Props) {
  return (
    <section aria-label={title} className="pt-2">
      <div className="flex items-center justify-between">
        <h2 className="min-w-0 flex-1 text-13 font-semibold text-muted">
          <button type="button" aria-expanded={open} onClick={onToggle} className="flex min-h-11 w-full items-center gap-2 rounded-row px-2.5 text-left hover:bg-selected/50 max-md:min-h-12">
            <span className="min-w-0 flex-1 truncate" title={title}>
              {title}
            </span>
            <Icon name={open ? "chevronDown" : "chevronRight"} size={16} />
          </button>
        </h2>
        {create && <IconButton icon="add" iconSize={18} label={create.label} tone="plain" onClick={create.run} />}
      </div>
      {note && <p className={`px-2.5 pb-1 text-12 ${errorText}`}>{note}</p>}
      {open && children}
      {below}
    </section>
  );
}
