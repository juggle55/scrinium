import type { CSSProperties, ReactNode } from "react";
import { describe } from "./format.ts";
import type { Entry } from "./layout.ts";
import { cancelled, filled as fill } from "../themes/data.ts";
import { t } from "../i18n";

type Props = {
  entry: Entry;
  timeZone: string;
  selected?: string;
  onOpen: (entry: Entry) => void;
  /** Filled with the colour of the calendar, otherwise plain text. */
  filled?: boolean;
  className?: string;
  style?: CSSProperties;
  children: ReactNode;
};

/** An event in any view. Its label tells screen readers everything. */
export default function EventButton({ entry, timeZone, selected, onOpen, filled, className = "", style, children }: Props) {
  const label = describe(entry, timeZone);
  const active = selected === entry.key;
  return (
    <button
      type="button"
      data-event={entry.key}
      aria-label={label}
      aria-expanded={active}
      title={label}
      onClick={() => onOpen(entry)}
      style={{ ...style, ...(filled && fill(entry.event.cancelled ? cancelled : entry.calendar.color)) }}
      className={`overflow-hidden text-left text-12 focus-visible:z-10 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-focus ${
        entry.event.cancelled || entry.event.declined ? "line-through" : ""
      } ${entry.event.declined ? "opacity-60" : ""
      } ${active ? "ring-2 ring-focus" : ""} ${filled ? "rounded-row" : "rounded-row hover:bg-selected/50"} ${className}`}
    >
      {children}
    </button>
  );
}

export function Dot({ entry }: { entry: Entry }) {
  return (
    <span
      className="h-2 w-2 shrink-0 rounded-full"
      style={{ backgroundColor: fill(entry.calendar.color).backgroundColor }}
    />
  );
}

export const eventTitle = (entry: Entry) => entry.event.title || t.event.noTitle;
