import { useLayoutEffect, useMemo, useRef } from "react";
import type { ViewProps } from "./CalendarPage";
import { daysBetween } from "./dates.ts";
import EventButton, { Dot, eventTitle } from "./EventButton";
import { formatDay, formatTime, longDay } from "./format.ts";
import { eventsOn, type Entry } from "./layout.ts";
import { t } from "../i18n";

/** The events of the coming days, without the empty ones. */
export default function List({ days, entries, today, timeZone, selected, onOpen, onDay, loading }: ViewProps & { loading: boolean }) {
  const scroller = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    scroller.current!.scrollTop = 0;
  }, [days]);
  const filled = useMemo(
    () => days.map((day) => ({ day, list: eventsOn(entries, day, days[0]) })).filter((d) => d.list.length > 0),
    [days, entries],
  );
  return (
    <div ref={scroller} className="min-h-0 flex-1 overflow-y-auto px-4 pb-6 md:px-6">
      {filled.length === 0 && !loading && (
        <p className="p-6 text-center text-sm text-zinc-500">{t.calendar.nothingInDays({ n: days.length })}</p>
      )}
      {filled.map(({ day, list }) => (
        <section key={day} aria-label={formatDay(day, longDay)} className="mx-auto max-w-3xl">
          <h2 className="sticky top-0 z-10 border-b border-zinc-200 bg-white pt-4 pb-1 text-sm dark:border-zinc-800 dark:bg-zinc-950">
            <button type="button" onClick={() => onDay(day)} className="font-semibold hover:underline">
              {formatDay(day, longDay)}
            </button>
            {day === today && <span className="ml-2 rounded-full bg-brand px-2 py-0.5 text-xs text-white">{t.calendar.today}</span>}
          </h2>
          <ul className="py-1">
            {list.map((entry) => (
              <li key={entry.key}>
                <EventButton
                  entry={entry}
                  {...{ timeZone, selected, onOpen }}
                  className="flex w-full scroll-mt-12 items-baseline gap-3 px-2 py-2 !text-sm"
                >
                  <span className="w-20 shrink-0 text-xs text-zinc-500 tabular-nums">{time(entry, day, timeZone)}</span>
                  <Dot entry={entry} />
                  <span className="min-w-0 flex-1">
                    <span className="block font-medium break-words">{eventTitle(entry)}</span>
                    {entry.event.location && (
                      <span className="block truncate text-xs text-zinc-500">{entry.event.location}</span>
                    )}
                  </span>
                </EventButton>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  );
}

function time({ event, firstDay, lastDay, long }: Entry, day: string, timeZone: string): string {
  if (long && firstDay !== lastDay) {
    return t.calendar.dayOf({ n: String(daysBetween(firstDay, day) + 1), total: String(daysBetween(firstDay, lastDay) + 1) });
  }
  if (event.allDay) {
    return t.calendar.allDay;
  }
  return firstDay < day ? t.calendar.until({ time: formatTime(event.end, timeZone) }) : formatTime(event.start, timeZone);
}
