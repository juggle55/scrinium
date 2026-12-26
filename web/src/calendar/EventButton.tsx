import type { CSSProperties, PointerEvent, ReactNode } from "react";
import { describe } from "./format.ts";
import type { Entry } from "./layout.ts";
import { cancelled, filled as fill } from "../themes/data.ts";

type Props = {
  entry: Entry;
  timeZone: string;
  selected?: string;
  onOpen: (entry: Entry) => void;
  /** A pointer goes down on it, perhaps to move it. */
  onGrab?: (entry: Entry, e: PointerEvent) => void;
  /** Filled with the colour of the calendar, otherwise plain text. */
  filled?: boolean;
  className?: string;
  style?: CSSProperties;
  children: ReactNode;
};

/** An event in any view. Its label tells screen readers everything. */
export default function EventButton({ entry, timeZone, selected, onOpen, onGrab, filled, className = "", style, children }: Props) {
  const label = describe(entry, timeZone);
  const active = selected === entry.key;
  return (
    <button
      type="button"
      data-event={entry.key}
      data-pending={entry.pending}
      aria-label={label}
      aria-expanded={entry.event.busy || entry.event.birthday ? undefined : active}
      title={label}
      aria-disabled={entry.event.busy || undefined}
      // The first click has opened it, and what is here now is something else.
      onClick={(e) => e.detail < 2 && !entry.event.busy && onOpen(entry)}
      onPointerDown={onGrab && ((e) => onGrab(entry, e))}
      style={{ ...style, ...(filled && fill(entry.event.cancelled ? cancelled : entry.calendar.color)) }}
      className={`overflow-hidden text-left text-12 focus-visible:z-10 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-focus ${
        entry.event.cancelled || entry.event.declined ? "line-through" : ""
      } ${entry.event.declined || entry.pending ? "opacity-60" : ""
      } ${entry.pending ? "in-data-lifted:opacity-90 in-data-lifted:shadow-float in-data-lifted:ring-2 in-data-lifted:ring-accent" : ""
      } ${onGrab ? "select-none [-webkit-touch-callout:none]" : ""
      } ${entry.event.busy ? "cursor-default italic" : ""
      } ${active ? "ring-2 ring-focus" : ""} ${filled ? "rounded-row" : "rounded-row hover:bg-selected/50"} ${className}`}
    >
      {children}
    </button>
  );
}
