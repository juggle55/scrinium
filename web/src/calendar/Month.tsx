import { useLayoutEffect, useMemo, useRef, useState } from "react";
import type { ViewProps } from "./CalendarPage";
import { weekNumber } from "./dates.ts";
import EventButton from "./EventButton";
import { eventTitle, formatDay, formatTime, longDay } from "./format.ts";
import { layoutRow, limitLanes } from "./layout.ts";
import { t } from "../i18n";
import { filled } from "../themes/data.ts";
import { Dot } from "../ui/Dot";
import { usePull } from "./usePull";

const laneHeight = 20;
const numberHeight = 26;
const numbersWidth = 28; // 1.75rem
const newEventTime = 9 * 60;
const columns = "1.75rem repeat(7, minmax(0, 1fr))";

/** Six weeks. How many events each day shows depends on the height. */
export default function Month({ days, entries, month, onPull, onDrop, onDraw, onDrawn, ...props }: ViewProps & { month: string }) {
  const scroller = useRef<HTMLDivElement>(null);
  const body = useRef<HTMLDivElement>(null);
  const [lanes, setLanes] = useState(3);
  useLayoutEffect(() => {
    const measure = () => setLanes(Math.max(1, Math.floor((body.current!.clientHeight / 6 - numberHeight - 3) / laneHeight)));
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(body.current!);
    return () => observer.disconnect();
  }, []);
  const weeks = useMemo(
    () =>
      Array.from({ length: 6 }, (_, i) => {
        const week = days.slice(i * 7, i * 7 + 7);
        return { week, bars: layoutRow(entries, week) };
      }),
    [days, entries],
  );
  const pull = usePull({
    scroller,
    spot: (x, y) => {
      const { left, top, width, height } = body.current!.getBoundingClientRect();
      const place = (share: number, count: number) => Math.min(count - 1, Math.max(0, Math.floor(share * count)));
      return { day: place((y - top) / height, 6) * 7 + place((x - left - numbersWidth) / (width - numbersWidth), 7), minutes: 0 };
    },
    area: () => {
      const { top, bottom } = scroller.current!.getBoundingClientRect();
      return [top, bottom];
    },
    onOpen: props.onOpen,
    onPull,
    onDrop,
    onDraw,
    onDrawn,
  });

  return (
    <div ref={scroller} className={`flex min-h-0 flex-1 flex-col overflow-y-auto max-md:pb-22 ${pull.className}`}>
      <div aria-hidden className="grid shrink-0 py-1 text-center text-12 text-muted" style={{ gridTemplateColumns: columns }}>
        <span />
        {days.slice(0, 7).map((day) => (
          <span key={day}>{formatDay(day, { weekday: "short" })}</span>
        ))}
      </div>
      <div ref={body} className="grid min-h-[24rem] flex-1 grid-rows-6">
        {weeks.map(({ week, bars }) => (
          <Week key={week[0]} week={week} month={month} {...props} onGrab={pull.grab} onHold={onDraw && pull.draw} {...limitLanes(bars, lanes, 7)} lanes={lanes} />
        ))}
      </div>
    </div>
  );
}

type WeekProps = Omit<ViewProps, "days" | "entries" | "onPull" | "onDrop" | "onDraw" | "onDrawn"> &
  ReturnType<typeof limitLanes> & { week: string[]; month: string; lanes: number; onGrab: ReturnType<typeof usePull>["grab"]; onHold?: ReturnType<typeof usePull>["draw"] };

function Week({ week, month, visible, more, lanes, today, timeZone, selected, onOpen, onGrab, onHold, onDay, onNew }: WeekProps) {
  return (
    <div
      className={`relative grid min-h-0 overflow-hidden border-t border-line ${onHold ? "select-none [-webkit-touch-callout:none]" : ""}`}
      style={{ gridTemplateColumns: columns, gridTemplateRows: `${numberHeight}px`, gridAutoRows: laneHeight }}
      onPointerDown={onHold}
      onClick={(e) => {
        const { left, width } = e.currentTarget.getBoundingClientRect();
        const column = Math.floor(((e.clientX - left - numbersWidth) / (width - numbersWidth)) * 7);
        if (e.target === e.currentTarget && e.detail < 2 && week[column]) {
          onNew?.(week[column], newEventTime);
        }
      }}
    >
      <span
        aria-label={t.calendar.week({ n: String(weekNumber(week)) })}
        role="img"
        className="col-start-1 row-start-1 pt-1.5 text-center text-11 text-muted"
      >
        {weekNumber(week)}
      </span>
      {week.map((day, i) => {
        const inside = day.startsWith(month);
        const here = visible.filter((b) => b.first === i);
        const total = visible.filter((b) => b.first <= i && b.last >= i).length + more[i];
        return (
          // In the order of the days, for the Tab key and screen readers.
          <div key={day} className="contents">
            <div
              aria-hidden
              className={`pointer-events-none absolute inset-y-0 border-l border-line ${
                inside ? "" : "bg-surface-side"
              }`}
              style={{ left: `calc(1.75rem + (100% - 1.75rem) * ${i} / 7)`, width: "calc((100% - 1.75rem) / 7)" }}
            />
            <button
              type="button"
              aria-label={`${formatDay(day, longDay)}${day === today ? `, ${t.calendar.isToday}` : ""}, ${t.calendar.events({ n: total })}`}
              onClick={() => onDay(day)}
              className="relative row-start-1 self-start justify-self-center pt-1 text-12 hover:underline"
              style={{ gridColumn: i + 2 }}
            >
              <span
                className={`inline-block min-w-5 rounded-full px-1 py-0.5 ${
                  day === today ? "bg-accent font-semibold text-on-accent" : inside ? "" : "text-muted"
                }`}
              >
                {day.endsWith("-01") ? formatDay(day, { day: "numeric", month: "short" }) : Number(day.slice(8))}
              </span>
            </button>
            {here.map(({ entry, first, last, lane, before, after }) => (
              <EventButton
                key={entry.key}
                entry={entry}
                {...{ timeZone, selected, onOpen, onGrab }}
                filled={entry.long}
                className={`relative z-[1] mb-0.5 px-1 leading-[18px] ${
                  entry.long
                    ? `truncate ${before ? "rounded-l-none" : "ml-0.5"} ${after ? "rounded-r-none" : "mr-0.5"}`
                    : "mx-0.5 flex items-center gap-1"
                }`}
                style={{ gridColumn: `${first + 2} / ${last + 3}`, gridRow: lane + 2 }}
              >
                {entry.long ? (
                  eventTitle(entry)
                ) : (
                  <>
                    <Dot color={filled(entry.calendar.color).backgroundColor} />
                    <span className="shrink-0 text-muted max-lg:hidden">{formatTime(entry.event.start, timeZone)}</span>
                    <span className="truncate max-md:text-clip">{eventTitle(entry)}</span>
                  </>
                )}
              </EventButton>
            ))}
            {more[i] > 0 && (
              <button
                type="button"
                aria-label={t.calendar.moreOn({ n: more[i], day: formatDay(day, longDay) })}
                onClick={() => onDay(day)}
                className="relative truncate px-1 text-left text-12 text-muted hover:underline"
                style={{ gridColumn: i + 2, gridRow: lanes + 1 }}
              >
                {t.calendar.more({ n: more[i] })}
              </button>
            )}
          </div>
        );
      })}
    </div>
  );
}
