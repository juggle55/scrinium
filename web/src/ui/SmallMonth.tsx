import { useEffect, useRef, useState } from "react";
import { addMonths, firstOfMonth, stepDay, visibleDays, type Day } from "../calendar/dates.ts";
import { formatDay, longDay } from "../calendar/format.ts";
import { t } from "../i18n";
import { IconButton } from "./IconButton";

type Props = {
  /** Any day of the month that shows. */
  month: Day;
  /** The arrows, and the keys that lead out of the month. */
  onMonth: (month: Day) => void;
  /** The day that was chosen. Tab leads there. */
  day: Day;
  today: Day;
  /** The days that are in view elsewhere. */
  inView: Day[];
  /** How many events each day has. Missing while they are loading. */
  events?: ReadonlyMap<Day, number>;
  /** With which day weeks begin: 1 is Monday, 7 is Sunday. */
  firstWeekday: number;
  onSelect: (day: Day) => void;
};

/** A month to jump with. The arrow keys move between the days, Page Up and Page Down between the months. */
export function SmallMonth({ month, onMonth, day, today, inView, events, firstWeekday, onSelect }: Props) {
  const days = visibleDays("month", month, firstWeekday, false);
  const [focused, setFocused] = useState<Day>();
  const inside = (d: Day | undefined) => d?.slice(0, 7) === month.slice(0, 7);
  const tabStop = [focused, day, today].find(inside) ?? firstOfMonth(month);
  const grid = useRef<HTMLDivElement>(null);
  const wanted = useRef<Day>(undefined);
  useEffect(() => {
    if (wanted.current) {
      grid.current?.querySelector<HTMLElement>(`[data-day="${wanted.current}"]`)?.focus();
      wanted.current = undefined;
    }
  });
  const arrow = "size-11 max-md:size-12";
  return (
    <section aria-label={t.calendar.month}>
      <div className="flex items-center">
        <h2 aria-live="polite" className="min-w-0 flex-1 truncate pl-2.5 text-14 font-semibold">
          {formatDay(firstOfMonth(month), { month: "long", year: "numeric" })}
        </h2>
        <IconButton icon="back" iconSize={16} label={t.calendar.previous.month} onClick={() => onMonth(addMonths(firstOfMonth(month), -1))} className={arrow} />
        <IconButton icon="chevronRight" iconSize={16} label={t.calendar.next.month} onClick={() => onMonth(addMonths(firstOfMonth(month), 1))} className={arrow} />
      </div>
      <div
        ref={grid}
        role="grid"
        aria-label={t.calendar.month}
        onKeyDown={(e) => {
          const at = (e.target as HTMLElement).dataset.day;
          const next = at && !e.altKey && !e.ctrlKey && !e.metaKey ? stepDay(e.key, at, firstWeekday) : undefined;
          if (next) {
            e.preventDefault();
            wanted.current = next;
            setFocused(next);
            if (!inside(next)) {
              onMonth(firstOfMonth(next));
            }
          }
        }}
      >
        <div role="row" className="grid grid-cols-7 pb-0.5 text-center text-11 text-muted">
          {days.slice(0, 7).map((d) => (
            <span key={d} role="columnheader" aria-label={formatDay(d, { weekday: "long" })}>
              {formatDay(d, { weekday: "short" })}
            </span>
          ))}
        </div>
        {[0, 1, 2, 3, 4, 5].map((row) => {
          const week = days.slice(row * 7, row * 7 + 7);
          const shown = week.map((d) => inView.includes(d));
          return (
            <div key={week[0]} role="row" className="grid grid-cols-7">
              {week.map((d, i) => {
                const count = events?.get(d) ?? 0;
                return (
                  // One field behind all days in view, with round ends.
                  <div
                    key={d}
                    role="gridcell"
                    aria-selected={shown[i]}
                    className={shown[i] ? `bg-selected ${shown[i - 1] ? "" : "rounded-l-row"} ${shown[i + 1] ? "" : "rounded-r-row"}` : ""}
                  >
                    <button
                      type="button"
                      data-day={d}
                      tabIndex={d === tabStop ? undefined : -1}
                      aria-current={d === today ? "date" : undefined}
                      aria-label={[formatDay(d, longDay), d === today && t.calendar.isToday, events && t.calendar.events({ n: count })].filter(Boolean).join(", ")}
                      onFocus={() => setFocused(d)}
                      onClick={() => onSelect(d)}
                      className={`group flex h-9 w-full flex-col items-center rounded-row pt-0.5 text-13 focus-visible:-outline-offset-2 max-md:h-11 ${
                        inside(d) ? "text-text" : "text-muted"
                      }`}
                    >
                      <span
                        className={`flex size-6 items-center justify-center rounded-full ${
                          d === today ? "bg-accent font-semibold text-on-accent" : "group-hover:bg-selected"
                        }`}
                      >
                        {Number(d.slice(8))}
                      </span>
                      {count > 0 && <span className="size-1 rounded-full bg-calendar" />}
                    </button>
                  </div>
                );
              })}
            </div>
          );
        })}
      </div>
    </section>
  );
}
