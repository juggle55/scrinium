import type { ReactNode } from "react";
import { AccountMark } from "./AccountMark";

type Props = {
  name: string;
  /** What stands below the name, such as the company. */
  detail?: string;
  /** An Avatar of 40 px. */
  children: ReactNode;
  current?: boolean;
  /** Whose contact it is, in lists with those of several accounts. */
  origin?: { name: string; initials: string; symbol?: string; picture?: string; color: string };
  onOpen: () => void;
  /** In a list, Tab leads to one row only, and the arrow keys to the others. */
  tabStop?: boolean;
};

/** The height of a row with the space below it, in rem. */
export const personRowHeight = { computer: 3.75, phone: 4.25 };

/** A person in a list: 58 px high on computers, 68 on phones. */
export function PersonRow({ name, detail, children, current = false, origin, onOpen, tabStop = true }: Props) {
  return (
    <button
      type="button"
      aria-current={current ? "true" : undefined}
      tabIndex={tabStop ? undefined : -1}
      onClick={onOpen}
      className={`flex h-14.5 w-full items-center gap-3 rounded-row px-2.5 text-left text-14 focus-visible:-outline-offset-2 max-md:h-17 max-md:rounded-none max-md:border-b max-md:border-line-soft max-md:px-3.5 max-md:text-15 ${
        current ? "bg-selected/80" : "hover:bg-selected/40"
      }`}
    >
      {children}
      <span className="min-w-0 flex-1">
        <span className="block truncate font-semibold">{name}</span>
        {detail && <span className="block truncate text-13 text-muted">{detail}</span>}
      </span>
      {origin && <AccountMark name={origin.name} initials={origin.initials} symbol={origin.symbol} picture={origin.picture} color={origin.color} />}
    </button>
  );
}
