// Dates and times as the chosen language writes them.

import { locale, t } from "../i18n/index.ts";
import type { Day } from "./dates.ts";
import type { Entry } from "./layout.ts";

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

/** The label of a line between the hours. */
export const formatHour = (hour: number) =>
  format({ hour: "numeric", timeZone: "UTC" }).format(Date.UTC(2026, 0, 1, hour));

/** When an event takes place, in full. */
export function formatWhen({ event, firstDay, lastDay }: Entry, timeZone: string): string {
  const options = { weekday: "short", day: "numeric", month: "long", year: "numeric" } as const;
  if (event.allDay) {
    return firstDay === lastDay ? formatDay(firstDay, options) : formatDays(firstDay, lastDay, options);
  }
  const f = format({ ...options, hour: "numeric", minute: "2-digit", timeZone });
  return event.start === event.end
    ? f.format(Date.parse(event.start))
    : f.formatRange(Date.parse(event.start), Date.parse(event.end));
}

/** For screen readers: day, time, title, calendar. */
export function describe(entry: Entry, timeZone: string): string {
  const { event, calendar } = entry;
  return [
    formatWhen(entry, timeZone),
    event.allDay && t.calendar.isAllDay,
    event.title || t.event.noTitle,
    event.cancelled && t.calendar.isCancelled,
    event.declined && t.calendar.isDeclined,
    calendar.name,
  ]
    .filter(Boolean)
    .join(", ");
}
