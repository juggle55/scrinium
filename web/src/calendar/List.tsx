import { useLayoutEffect, useMemo, useRef } from "react";
import type { ViewProps } from "./CalendarPage";
import EventButton from "./EventButton";
import { describe, eventTitle, formatDay, formatTimeOn, longDay } from "./format.ts";
import { eventsOn, type Entry } from "./layout.ts";
import { t } from "../i18n";
import { tick, useMarked } from "../tasks/edit.ts";
import { Tick } from "../tasks/TaskRow";
import { filled } from "../themes/data.ts";
import { Dot } from "../ui/Dot";

/** The events of the coming days, without the empty ones. */
export default function List({ days, entries, today, timeZone, selected, onOpen, onDay, loading }: ViewProps & { loading: boolean }) {
  const scroller = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    scroller.current!.scrollTop = 0;
  }, [days]);
  const used = useMemo(
    () => days.map((day) => ({ day, list: eventsOn(entries, day, days[0]) })).filter((d) => d.list.length > 0),
    [days, entries],
  );
  return (
    <div ref={scroller} className="min-h-0 flex-1 overflow-y-auto px-3.5 pb-6 max-md:pb-22 md:px-4.5">
      {used.length === 0 && !loading && (
        <p className="p-6 text-center text-14 text-muted">{t.calendar.nothingInDays({ n: days.length })}</p>
      )}
      {used.map(({ day, list }) => (
        <section key={day} aria-label={formatDay(day, longDay)} className="mx-auto max-w-3xl">
          <h2 className="sticky top-0 z-10 flex items-center border-b border-line bg-surface-list pt-1 text-15">
            <button type="button" onClick={() => onDay(day)} className="min-h-11 rounded-row px-2 text-left font-semibold hover:underline max-md:min-h-12">
              {formatDay(day, longDay)}
            </button>
            {day === today && <span className="ml-1 rounded-full bg-accent px-2 py-0.5 text-12 text-on-accent">{t.calendar.today}</span>}
          </h2>
          <ul className="py-1">
            {list.map((entry) =>
              entry.task ? (
                <TaskLine key={entry.key} {...{ entry, timeZone, onOpen }} />
              ) : (
                <li key={entry.key}>
                  <EventButton
                    entry={entry}
                    {...{ timeZone, selected, onOpen }}
                    className="flex min-h-11 w-full scroll-mt-14 items-baseline gap-3 px-2 py-3 !text-14 max-md:min-h-12 max-md:!text-15"
                  >
                    <span className="w-20 shrink-0 text-13 text-muted tabular-nums">{formatTimeOn(entry, day, timeZone)}</span>
                    <Dot color={filled(entry.calendar.color).backgroundColor} />
                    <span className="min-w-0 flex-1">
                      <span className="block font-medium break-words">{eventTitle(entry)}</span>
                      {entry.event.location && (
                        <span className="block truncate text-13 text-muted">{entry.event.location}</span>
                      )}
                    </span>
                  </EventButton>
                </li>
              ),
            )}
          </ul>
        </section>
      ))}
    </div>
  );
}

/** A task on the day it is due. In the place of the dot is what ticks it off. */
function TaskLine({ entry, timeZone, onOpen }: { entry: Entry; timeZone: string; onOpen: (entry: Entry) => void }) {
  const task = entry.task!;
  const marked = useMarked().get(task.id);
  return (
    <li data-due={task.id} className="flex items-start rounded-row pl-2 hover:bg-selected/50">
      <span className="w-18 shrink-0 py-3 text-13 text-muted tabular-nums">{!task.allDay && formatTimeOn(entry, entry.firstDay, timeZone)}</span>
      <Tick title={task.title} done={!!marked} priority={task.priority} color={filled(entry.calendar.color).backgroundColor} disabled={entry.calendar.readOnly || marked !== undefined} onTick={() => void tick(task)} />
      <button
        type="button"
        aria-label={describe(entry, timeZone)}
        onClick={() => onOpen(entry)}
        className={`min-h-11 min-w-0 flex-1 self-stretch text-left text-14 font-medium break-words focus-visible:-outline-offset-2 max-md:min-h-12 max-md:text-15 ${marked ? "text-muted line-through" : ""}`}
      >
        {eventTitle(entry)}
      </button>
    </li>
  );
}
