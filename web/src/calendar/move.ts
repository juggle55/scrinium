// Moving events with a pointer, and pulling new ones, without React.

import type { Calendar } from "../api";
import { addDays, daysBetween, later, momentOf, wall, type Day, type Wall } from "./dates.ts";
import { minutesOf, moveStart, toTime, type Values } from "./form.ts";
import { toEntry, type Entry } from "./layout.ts";

/** How far an event is pulled, on the clock: all of it, or only its end. */
export type Pull = { edge: "move" | "end"; days: number; minutes: number };

/** A place in a view: a day, counted from the first one, and the minutes since midnight. */
export type Spot = { day: number; minutes: number };

export const step = 15;
const inSteps = (minutes: number) => Math.round(minutes / step) * step;
const between = (low: number, value: number, high: number) => Math.min(high, Math.max(low, value));

/** Whether the user may move an event. */
export const canMove = ({ event, calendar, task }: Entry) => !task && !calendar.readOnly && !event.busy && !event.fixed;

const wallLength = ({ start, end }: { start: Wall; end: Wall }) => daysBetween(start.day, end.day) * 1440 + end.minutes - start.minutes;

/** What pulling an event from one place to another means. */
export function pullOf(entry: Entry, edge: Pull["edge"], from: Spot, to: Spot): Pull {
  const days = to.day - from.day;
  const minutes = inSteps(to.minutes - from.minutes);
  if (edge === "end") {
    const length = wallLength(entry);
    // It does not end before it has begun, and does not become a bar above the hours.
    return { edge, days: 0, minutes: between(Math.min(0, step - length), days * 1440 + minutes, Math.max(0, 1440 - step - length)) };
  }
  const { start } = entry;
  // It begins on the day where the pointer is.
  return { edge, days, minutes: entry.long ? 0 : between(-start.minutes, minutes, Math.max(0, 1440 - step - start.minutes)) };
}

export const isStill = (pull: Pull) => pull.days === 0 && pull.minutes === 0;

/** The time of a new event. Of whole days, end is the last one. */
export type Draft = { start: Wall; end: Wall; allDay: boolean };

/**
 * The time from one place to another, whichever comes first: all steps that the pointer has touched, or all days. Without
 * a second place, it is what a click would make of the first one.
 */
export function draftOf(days: Day[], from: Spot, to: Spot | undefined, allDay: boolean, zone: string): Draft {
  const [a, b] = [from, to ?? from].sort((x, y) => x.day - y.day || x.minutes - y.minutes);
  if (allDay) {
    return { allDay, start: { day: days[a.day], minutes: 0 }, end: { day: days[b.day], minutes: 0 } };
  }
  const place = ({ day, minutes }: Spot, size: number): Wall => ({ day: days[day], minutes: Math.floor(between(0, minutes, 1439) / size) * size });
  const start = momentOf(place(a, to ? step : 30), zone);
  const end = momentOf(later(place(b, to ? step : 30), to ? step : 60), zone);
  // An hour that the clock leaves out has no length.
  return { allDay, start: wall(start, zone), end: wall(end > start ? end : start + step * 60_000, zone) };
}

/** What the page shows of it. */
export function drawnEntry({ start, end, allDay }: Draft, calendar: Calendar, zone: string): Entry {
  const iso = (at: Wall) => new Date(momentOf(at, zone)).toISOString();
  const times = allDay ? { start: start.day, end: addDays(end.day, 1) } : { start: iso(start), end: iso(end) };
  const event = { eventId: 0, calendarId: calendar.id, key: "new", ...times, allDay, title: "", location: "", repeats: false, cancelled: false, declined: false, incomplete: false, fixed: true };
  return { ...toEntry(event, calendar, zone), pending: true, drawn: true };
}

/** The event as it would be, for the page. */
export function moved(entry: Entry, pull: Pull, zone: string): Entry {
  const { event, calendar } = entry;
  const by = pull.days * 1440 + pull.minutes;
  if (event.allDay) {
    return { ...toEntry({ ...event, start: addDays(event.start, pull.days), end: addDays(event.end, pull.days) }, calendar, zone), pending: true };
  }
  const start = pull.edge === "end" ? Date.parse(event.start) : momentOf(later(entry.start, by), zone);
  const end = Math.max(start, momentOf(later(entry.end, by), zone));
  const iso = (ms: number) => new Date(ms).toISOString();
  return { ...toEntry({ ...event, start: iso(start), end: iso(end) }, calendar, zone), pending: true };
}

/** The same in the form. The clock is the one of the event, whatever it shows here. All events of a series go as far as this one. */
export function pullValues(v: Values, { edge, days, minutes }: Pull): Values {
  const by = days * 1440 + minutes;
  const start: Wall = { day: v.startDay, minutes: minutesOf(v.startTime) };
  if (edge === "end") {
    const asked = later({ day: v.endDay, minutes: minutesOf(v.endTime) }, by);
    const first = later(start, step);
    const end = wallLength({ start: first, end: asked }) < 0 ? first : asked;
    return { ...v, endDay: end.day, endTime: toTime(end.minutes) };
  }
  if (v.allDay) {
    return shiftWeekdays(moveStart(v, addDays(v.startDay, days), v.startTime), v);
  }
  const to = later(start, by);
  return shiftWeekdays(moveStart(v, to.day, toTime(to.minutes)), v);
}

/** The form moves only the weekday that the series starts on. Pulled, all of them move. */
function shiftWeekdays(now: Values, before: Values): Values {
  const days = daysBetween(before.startDay, now.startDay);
  return { ...now, weekdays: before.weekdays.map((d) => (((d + days) % 7) + 7) % 7) };
}
