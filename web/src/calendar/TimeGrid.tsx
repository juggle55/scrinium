import { useLayoutEffect, useMemo, useRef } from "react";
import type { ViewProps } from "./CalendarPage";
import { wall } from "./dates.ts";
import EventButton, { eventTitle } from "./EventButton";
import { formatDay, formatHour, formatTime, longDay } from "./format.ts";
import { dayMinutes, layoutDay, layoutRow } from "./layout.ts";
import { t } from "../i18n";

const hourHeight = 48;
const firstHour = 7.5; // what the view starts with
const laneHeight = 22;
const pixels = (minutes: number) => (minutes / 60) * hourHeight;

/** One or more days with the hours down the side. */
export default function TimeGrid({ days, entries, today, now, timeZone, selected, onOpen, onDay, onNew }: ViewProps) {
  const scroller = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    scroller.current!.scrollTop = firstHour * hourHeight;
  }, []);

  const bars = useMemo(() => layoutRow(entries.filter((e) => e.long), days), [entries, days]);
  const boxes = useMemo(() => days.map((day) => layoutDay(entries, day)), [entries, days]);
  const lanes = bars.reduce((most, b) => Math.max(most, b.lane + 1), 0);
  const columns = { gridTemplateColumns: `3.25rem repeat(${days.length}, minmax(0, 1fr))` };
  const common = { timeZone, selected, onOpen };

  return (
    // Without the anchor, all-day events that load later do not move the hours away.
    <div ref={scroller} className="min-h-0 flex-1 overflow-y-auto [overflow-anchor:none] [scrollbar-gutter:stable]">
      <div className="sticky top-0 z-20 border-b border-zinc-200 bg-white dark:border-zinc-800 dark:bg-zinc-950">
        <div className="grid" style={columns}>
          <span />
          {days.map((day) => (
            <button
              key={day}
              type="button"
              aria-label={formatDay(day, longDay) + (day === today ? `, ${t.calendar.isToday}` : "")}
              onClick={() => onDay(day)}
              className="py-1.5 text-center text-xs hover:underline"
            >
              <span className="text-zinc-500">{formatDay(day, { weekday: "short" })}</span>{" "}
              <span
                className={`inline-block min-w-6 rounded-full px-1 py-0.5 font-semibold ${day === today ? "bg-brand text-white" : ""}`}
              >
                {Number(day.slice(8))}
              </span>
            </button>
          ))}
        </div>
        {lanes > 0 && (
          <div className="max-h-36 overflow-y-auto">
            <div className="grid gap-y-0.5 pb-1" style={{ ...columns, gridAutoRows: laneHeight - 2 }}>
              <span className="pr-2 text-right text-[0.65rem] leading-5 text-zinc-500">{t.calendar.isAllDay}</span>
              {bars.map((b) => (
                <EventButton
                  key={b.entry.key}
                  entry={b.entry}
                  {...common}
                  filled
                  className={`mx-0.5 truncate px-1.5 ${b.before ? "ml-0 rounded-l-none" : ""} ${b.after ? "mr-0 rounded-r-none" : ""}`}
                  style={{ gridColumn: `${b.first + 2} / ${b.last + 3}`, gridRow: b.lane + 1 }}
                >
                  {eventTitle(b.entry)}
                </EventButton>
              ))}
            </div>
          </div>
        )}
      </div>
      <div className="relative grid" style={{ ...columns, height: 24 * hourHeight }}>
        <div aria-hidden className="relative">
          {Array.from({ length: 23 }, (_, i) => (
            <span
              key={i}
              className="absolute right-2 -translate-y-1/2 text-[0.65rem] whitespace-nowrap text-zinc-500"
              style={{ top: (i + 1) * hourHeight }}
            >
              {formatHour(i + 1)}
            </span>
          ))}
        </div>
        {days.map((day, i) => (
          <div
            key={day}
            className="relative border-l border-zinc-200 bg-[linear-gradient(to_bottom,var(--color-zinc-200)_1px,transparent_1px)] dark:border-zinc-800 dark:bg-[linear-gradient(to_bottom,var(--color-zinc-800)_1px,transparent_1px)]"
            style={{ backgroundSize: `100% ${hourHeight}px` }}
            // The button and "c" do the same for the keyboard.
            onClick={(e) => {
              if (e.target === e.currentTarget) {
                const y = e.clientY - e.currentTarget.getBoundingClientRect().top;
                onNew?.(day, Math.min(47, Math.max(0, Math.floor((y / hourHeight) * 2))) * 30);
              }
            }}
          >
            {boxes[i].map((b) => (
              <EventButton
                key={b.entry.key}
                entry={b.entry}
                {...common}
                filled
                // Room for the sticky header when the Tab key scrolls here.
                className="absolute flex scroll-mt-48 scroll-mb-8 flex-col border border-white px-1 leading-4 dark:border-zinc-950"
                style={{
                  top: pixels(b.from),
                  height: pixels(b.to - b.from),
                  left: `${(b.column / b.columns) * 100}%`,
                  width: `calc(${100 / b.columns}% - 2px)`,
                }}
              >
                <span className="w-full shrink-0 truncate font-medium">{eventTitle(b.entry)}</span>
                {b.to - b.from >= 40 && (
                  <span className="w-full truncate">
                    {formatTime(b.entry.event.start, timeZone)}
                    {b.entry.event.location && ` · ${b.entry.event.location}`}
                  </span>
                )}
              </EventButton>
            ))}
            {day === today && (
              <div
                aria-hidden
                className="pointer-events-none absolute inset-x-0 z-10 h-0.5 bg-red-600 before:absolute before:-top-1 before:-left-1 before:h-2.5 before:w-2.5 before:rounded-full before:bg-red-600"
                style={{ top: (wall(now, timeZone).minutes / dayMinutes) * 24 * hourHeight }}
              />
            )}
          </div>
        ))}
      </div>
    </div>
  );
}
