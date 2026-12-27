// Dates and times as the chosen language writes them.

import { locale, t } from "../i18n/index.ts";
import { daysBetween, type Day, type View } from "./dates.ts";
import type { Entry } from "./layout.ts";
import { collectionLabel } from "../sharing.ts";

const formats = new Map<string, Intl.DateTimeFormat>();

function format(options: Intl.DateTimeFormatOptions): Intl.DateTimeFormat {
  const key = locale + JSON.stringify(options);
  let f = formats.get(key);
  if (!f) {
    f = new Intl.DateTimeFormat(locale, options);
    formats.set(key, f);
  }
  return f;
}

/** Noon in UTC stands for the day, and is only ever formatted in UTC. */
const noon = (day: Day) => Date.parse(`${day}T12:00:00Z`);

export const formatDay = (day: Day, options: Intl.DateTimeFormatOptions) =>
  format({ ...options, timeZone: "UTC" }).format(noon(day));
export const formatDays = (first: Day, last: Day, options: Intl.DateTimeFormatOptions) =>
  format({ ...options, timeZone: "UTC" }).formatRange(noon(first), noon(last));

export const longDay = { weekday: "long", day: "numeric", month: "long", year: "numeric" } as const;

export const formatTime = (iso: string, timeZone: string) => format({ timeStyle: "short", timeZone }).format(Date.parse(iso));

/** From when to when, with the days if there are two. */
export const formatTimes = (start: string, end: string, timeZone: string) =>
  format({ hour: "numeric", minute: "2-digit", timeZone }).formatRange(Date.parse(start), Date.parse(end));

/** The label of a line between the hours. */
export const formatHour = (hour: number) =>
  format({ hour: "numeric", timeZone: "UTC" }).format(Date.UTC(2026, 0, 1, hour));

/** When an event takes place, in full, or short and without the year. */
export function formatWhen({ event, firstDay, lastDay }: Entry, timeZone: string, short = false): string {
  const options: Intl.DateTimeFormatOptions = { weekday: "short", day: "numeric", ...(short ? { month: "short" } : { month: "long", year: "numeric" }) };
  if (event.allDay) {
    return firstDay === lastDay ? formatDay(firstDay, options) : formatDays(firstDay, lastDay, options);
  }
  const f = format({ ...options, hour: "numeric", minute: "2-digit", timeZone });
  return event.start === event.end
    ? f.format(Date.parse(event.start))
    : f.formatRange(Date.parse(event.start), Date.parse(event.end));
}

/** A private event of someone else says only that they are busy, and a birthday how old someone is. */
export const eventTitle = ({ event, drawn }: Entry) =>
  drawn ? t.form.create : event.busy ? t.event.busy : event.birthday?.age ? t.birthdays.withAge({ name: event.title, age: String(event.birthday.age) }) : event.title || t.event.noTitle;

/** For screen readers: day, time, title, calendar. */
export function describe(entry: Entry, timeZone: string): string {
  const { event, calendar, task } = entry;
  if (task) {
    return [t.tasks.what, eventTitle(entry), t.tasks.dueOn({ date: formatWhen(entry, timeZone) + (task.allDay ? "" : `, ${formatTime(task.due, timeZone)}`) }), collectionLabel(calendar)].join(", ");
  }
  return [
    formatWhen(entry, timeZone),
    event.allDay && t.calendar.isAllDay,
    eventTitle(entry),
    event.cancelled && t.calendar.isCancelled,
    event.declined && t.calendar.isDeclined,
    collectionLabel(calendar),
  ]
    .filter(Boolean)
    .join(", ");
}

/** The heading of a period. On phones it is short and leaves out the year, which is in the line below. */
export function formatPeriod(view: View, day: Day, days: Day[], narrow: boolean): string {
  if (view === "month") {
    return formatDay(day, { month: "long", year: "numeric" });
  }
  if (view === "day") {
    return formatDay(day, narrow ? { weekday: "short", day: "numeric", month: "long" } : longDay);
  }
  const [first, last] = [days[0], days.at(-1)!];
  if (!narrow) {
    // Two names of months are only short enough if both are.
    return formatDays(first, last, { day: "numeric", month: first.slice(0, 7) === last.slice(0, 7) ? "long" : "short", year: "numeric" });
  }
  const options = { day: "numeric", month: "short" } as const;
  // Across years, formatRange would add both of them.
  return first.slice(0, 4) === last.slice(0, 4) ? formatDays(first, last, options) : `${formatDay(first, options)} – ${formatDay(last, options)}`;
}

/** The year or the years of a period. */
export const formatYears = (days: Day[]) => formatDays(days[0], days.at(-1)!, { year: "numeric" });

/** The time of an event in the list of one day. */
export function formatTimeOn({ event, firstDay, lastDay, long, task }: Entry, day: Day, timeZone: string): string {
  if (task) {
    return task.allDay ? t.tasks.what : formatTime(task.due, timeZone);
  }
  if (long && firstDay !== lastDay) {
    return t.calendar.dayOf({ n: String(daysBetween(firstDay, day) + 1), total: String(daysBetween(firstDay, lastDay) + 1) });
  }
  if (event.allDay) {
    return t.calendar.allDay;
  }
  return firstDay < day ? t.calendar.until({ time: formatTime(event.end, timeZone) }) : formatTime(event.start, timeZone);
}
