import { useLayoutEffect, useMemo, useRef, type CSSProperties } from "react";
import type { ViewProps } from "./CalendarPage";
import { wall } from "./dates.ts";
import EventButton from "./EventButton";
import { eventTitle, formatDay, formatHour, formatTime, formatTimes, longDay } from "./format.ts";
import { dayMinutes, layoutDay, layoutRow } from "./layout.ts";
import { t } from "../i18n";
import { canMove } from "./move.ts";
import { usePull } from "./usePull";

const hourHeight = 48;
const firstHour = 7.5; // what the view starts with
const laneHeight = 22;
const hoursWidth = 60; // 3.75rem
const pixels = (minutes: number) => (minutes / 60) * hourHeight;

/** One or more days with the hours down the side. */
export default function TimeGrid({ days, entries, today, now, timeZone, selected, onOpen, onDay, onNew, onPull, onDrop, onDraw, onDrawn }: ViewProps) {
  const scroller = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    scroller.current!.scrollTop = firstHour * hourHeight;
  }, []);

  const bars = useMemo(() => layoutRow(entries.filter((e) => e.long), days), [entries, days]);
  const boxes = useMemo(() => days.map((day) => layoutDay(entries, day)), [entries, days]);
  const lanes = bars.reduce((most, b) => Math.max(most, b.lane + 1), 0);
  const columns = { gridTemplateColumns: `3.75rem repeat(${days.length}, minmax(0, 1fr))` };
  const head = useRef<HTMLDivElement>(null);
  const body = useRef<HTMLDivElement>(null);
  const pull = usePull({
    scroller,
    spot: (x, y) => {
      const { left, top, width } = body.current!.getBoundingClientRect();
      const column = Math.floor(((x - left - hoursWidth) / (width - hoursWidth)) * days.length);
      return { day: Math.min(days.length - 1, Math.max(0, column)), minutes: ((y - top) / hourHeight) * 60 };
    },
    // Bars stay above the hours, wherever those are.
    area: (entry) => (entry?.long ? undefined : [head.current!.getBoundingClientRect().bottom, scroller.current!.getBoundingClientRect().bottom]),
    onOpen,
    onPull,
    onDrop,
    onDraw,
    onDrawn,
  });
  const common = { timeZone, selected, onOpen, onGrab: pull.grab };

  return (
    // Without the anchor, all-day events that load later do not move the hours away.
    <div ref={scroller} className={`min-h-0 flex-1 overflow-y-auto [overflow-anchor:none] [scrollbar-gutter:stable] max-md:pb-22 ${pull.className}`}>
      <div ref={head} className="sticky top-0 z-20 border-b border-line bg-surface-list">
        <div className="grid" style={columns}>
          <span />
          {days.map((day) => (
            <button
              key={day}
              type="button"
              aria-label={formatDay(day, longDay) + (day === today ? `, ${t.calendar.isToday}` : "")}
              onClick={() => onDay(day)}
              className="flex min-h-11 items-center justify-center gap-1.5 text-12 focus-visible:-outline-offset-2 hover:underline max-md:min-h-12"
            >
              <span className="text-muted">{formatDay(day, { weekday: "short" })}</span>
              <span
                className={`flex h-6.5 min-w-6.5 items-center justify-center rounded-full px-1 text-14 font-semibold ${day === today ? "bg-accent text-on-accent" : ""}`}
              >
                {Number(day.slice(8))}
              </span>
            </button>
          ))}
        </div>
        {lanes > 0 && (
          <div className="max-h-36 overflow-y-auto">
            <div className="grid gap-y-0.5 pb-1" style={{ ...columns, gridAutoRows: laneHeight - 2 }}>
              <span className="pr-2 text-right text-11 leading-5 text-muted">{t.calendar.isAllDay}</span>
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
      <div ref={body} className="relative grid" style={{ ...columns, height: 24 * hourHeight }}>
        <div aria-hidden className="relative">
          {Array.from({ length: 23 }, (_, i) => (
            <span
              key={i}
              className="absolute right-2 -translate-y-1/2 text-11 whitespace-nowrap text-muted"
              style={{ top: (i + 1) * hourHeight }}
            >
              {formatHour(i + 1)}
            </span>
          ))}
        </div>
        {days.map((day, i) => (
          <div
            key={day}
            className={`relative border-l border-line bg-[linear-gradient(to_bottom,var(--line)_1px,transparent_1px)] ${onDraw ? "select-none [-webkit-touch-callout:none]" : ""}`}
            style={{ backgroundSize: `100% ${hourHeight}px` }}
            onPointerDown={pull.draw}
            // The button and "c" do the same for the keyboard.
            onClick={(e) => {
              if (e.target === e.currentTarget && e.detail < 2) {
                const y = e.clientY - e.currentTarget.getBoundingClientRect().top;
                onNew?.(day, Math.min(47, Math.max(0, Math.floor((y / hourHeight) * 2))) * 30);
              }
            }}
          >
            {day === today && (
              // Behind the events: across a title, it would look like one that was cancelled. The dot stays in front.
              <div aria-hidden data-now className="pointer-events-none" style={{ "--now": `${(wall(now, timeZone).minutes / dayMinutes) * 24 * hourHeight}px` } as CSSProperties}>
                <span className="absolute inset-x-0 top-(--now) h-0.5 bg-danger" />
                <span className="absolute top-(--now) -left-1 z-10 -mt-1 h-2.5 w-2.5 rounded-full bg-danger" />
              </div>
            )}
            {boxes[i].map((b) => (
              <EventButton
                key={b.entry.key}
                entry={b.entry}
                {...common}
                filled
                // Room for the sticky header when the Tab key scrolls here.
                className="absolute flex scroll-mt-48 scroll-mb-8 flex-col border border-surface-list px-1.5 py-0.5 leading-4"
                style={{
                  top: pixels(b.from),
                  height: pixels(b.to - b.from),
                  left: `${(b.column / b.columns) * 100}%`,
                  width: `calc(${100 / b.columns}% - 2px)`,
                }}
              >
                <span className="w-full shrink-0 truncate font-medium">{b.entry.drawn ? formatTimes(b.entry.event.start, b.entry.event.end, timeZone) : eventTitle(b.entry)}</span>
                {b.to - b.from >= 40 && !b.entry.drawn && (
                  <span className="w-full truncate">
                    {formatTime(b.entry.event.start, timeZone)}
                    {b.entry.event.location && ` · ${b.entry.event.location}`}
                  </span>
                )}
                {b.entry.lastDay === day && canMove(b.entry) && <span data-edge className="absolute inset-x-0 bottom-0 h-1.5 cursor-ns-resize max-md:hidden" />}
              </EventButton>
            ))}
          </div>
        ))}
      </div>
    </div>
  );
}
