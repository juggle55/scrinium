import type { ReactNode } from "react";
import type { Dropping } from "./dropping.ts";
import { Icon } from "./Icon";

export type Fold = { open: boolean; onToggle: () => void };

type Props = {
  title: string;
  /** If the title opens and closes it. */
  fold?: Fold;
  /** At the end of the title: a button that adds something. */
  action?: ReactNode;
  /** The first row says the same as the title, so only screen readers get it. */
  quiet?: boolean;
  /** What happens while something is dragged over the title. */
  drop?: Dropping;
  children: ReactNode;
};

/** A part of the column with a small heading, and a line above it if it is not the first. */
export function ColumnPart({ title, fold, action, quiet = false, drop, children }: Props) {
  return (
    <section aria-label={title} className="not-first:mt-3 not-first:border-t not-first:border-line not-first:pt-3">
      {!quiet && (
        <div {...drop} className={`flex items-center text-muted ${fold || action ? "-mt-2" : "pb-1"}`}>
          <h2 className="min-w-0 flex-1 text-label font-semibold uppercase">
            {fold ? (
              <button type="button" aria-expanded={fold.open} onClick={fold.onToggle} className="flex min-h-11 w-full items-center gap-2 rounded-row px-2 text-left tracking-[inherit] uppercase hover:bg-selected/50 max-md:min-h-12">
                <span className="truncate">{title}</span>
                <Icon name={fold.open ? "chevronDown" : "chevronRight"} size={14} />
              </button>
            ) : (
              <span className="px-2">{title}</span>
            )}
          </h2>
          {action}
        </div>
      )}
      {(!fold || fold.open) && children}
    </section>
  );
}
