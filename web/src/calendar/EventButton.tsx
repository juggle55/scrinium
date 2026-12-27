import type { CSSProperties, PointerEvent, ReactNode } from "react";
import { describe, formatTime } from "./format.ts";
import { tick, useMarked } from "../tasks/edit.ts";
import { Tick } from "../tasks/TaskRow";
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

/** An event in any view, or a task on the day it is due. Its label tells screen readers everything. */
export default function EventButton(props: Props) {
  return props.entry.task ? <TaskButton {...props} /> : <Button {...props} />;
}

/** Two buttons: one opens it, and one ticks it off. It is above the hours, where everything is filled. */
function TaskButton({ entry, timeZone, onOpen, className = "", style, children }: Props) {
  const task = entry.task!;
  const label = describe(entry, timeZone);
  const marked = useMarked().get(task.id);
  return (
    <div
      data-event={entry.key}
      data-due={task.id}
      title={label}
      style={{ ...style, ...fill(entry.calendar.color) }}
      className={`flex overflow-hidden text-12 ${className}`}
    >
      <Tick small title={task.title} done={!!marked} priority={task.priority} disabled={entry.calendar.readOnly || marked !== undefined} onTick={() => void tick(task)} />
      <button
        type="button"
        aria-label={label}
        onClick={() => onOpen(entry)}
        className={`min-w-0 flex-1 truncate pl-0.5 text-left focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-focus ${marked ? "line-through" : ""}`}
      >
        {!task.allDay ? `${formatTime(task.due, timeZone)} ` : ""}
        {children}
      </button>
    </div>
  );
}

function Button({ entry, timeZone, selected, onOpen, onGrab, filled, className = "", style, children }: Props) {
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
      } ${entry.drawn ? "opacity-90 shadow-float ring-2 ring-accent" : entry.event.declined || entry.pending ? "opacity-60" : ""
      } ${entry.pending ? "in-data-lifted:opacity-90 in-data-lifted:shadow-float in-data-lifted:ring-2 in-data-lifted:ring-accent" : ""
      } ${onGrab ? "select-none [-webkit-touch-callout:none]" : ""
      } ${entry.event.busy ? "cursor-default italic" : ""
      } ${active ? "ring-2 ring-focus" : ""} ${filled ? "rounded-row" : "rounded-row hover:bg-selected/50"} ${className}`}
    >
      {children}
    </button>
  );
}
