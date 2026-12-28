// Where events go on the page, without React.

import { addDays, daysBetween, wall, type Day, type Wall } from "./dates.ts";
import type { Calendar, CalendarEvent, Task, TaskList } from "../api";

/** An event with everything needed to draw it. */
export type Entry = {
  key: string;
  event: CalendarEvent;
  calendar: Calendar;
  start: Wall;
  end: Wall;
  /** The days it touches. lastDay is included. */
  firstDay: Day;
  lastDay: Day;
  /** Whole days, or at least 24 hours: a bar instead of a box between hours. */
  long: boolean;
  /** It is being moved, and shows where it would go. */
  pending?: boolean;
  /** It is no event yet: the time that is being pulled for a new one. */
  drawn?: boolean;
  /** It is no event, but a task on the day it is due. */
  task?: Task;
};

/** A task above the hours, also if it has a time. */
export function taskEntry(task: Task, list: TaskList, day: Day): Entry {
  const event: CalendarEvent = {
    eventId: 0, calendarId: list.id, key: `task:${task.id}`, start: day, end: addDays(day, 1), allDay: true, title: task.title, location: "", repeats: task.repeats, cancelled: false, declined: false, incomplete: false, fixed: true,
  };
  const calendar: Calendar = { id: list.id, accountId: list.accountId, name: list.name, color: list.color, readOnly: list.readOnly, serverReadOnly: list.serverReadOnly, hidden: list.hidden, unreadable: 0, invitations: false, owner: list.owner };
  return { ...toEntry(event, calendar, "UTC"), task };
}

export function toEntry(event: CalendarEvent, calendar: Calendar, zone: string): Entry {
  const base = { key: `${event.eventId}:${event.key}`, event, calendar };
  if (event.allDay) {
    const before = addDays(event.end, -1);
    return {
      ...base,
      start: { day: event.start, minutes: 0 },
      end: { day: event.end, minutes: 0 },
      firstDay: event.start,
      lastDay: before < event.start ? event.start : before,
      long: true,
    };
  }
  const from = Date.parse(event.start);
  const to = Date.parse(event.end);
  const start = wall(from, zone);
  return {
    ...base,
    start,
    end: wall(to, zone),
    firstDay: start.day,
    // One that ends at midnight does not touch the next day.
    lastDay: to > from ? wall(to - 1, zone).day : start.day,
    long: to - from >= 86_400_000,
  };
}

// --- between the hours ---------------------------------------------------------

export const dayMinutes = 24 * 60;
/** Shorter events are drawn this long, so that the title fits. */
const minMinutes = 25;

type Box = {
  entry: Entry;
  /** Minutes on the clock since midnight. */
  from: number;
  to: number;
  /** Out of how many equal columns this box has which one. */
  column: number;
  columns: number;
};

/** The boxes of one day. Events that overlap share the width. */
export function layoutDay(entries: Entry[], day: Day): Box[] {
  const boxes = entries
    .filter((e) => !e.long && e.firstDay <= day && e.lastDay >= day)
    .map((entry): Box => {
      let from = entry.firstDay === day ? entry.start.minutes : 0;
      let to = entry.lastDay > day ? dayMinutes : entry.end.day > day ? dayMinutes : entry.end.minutes;
      if (entry.firstDay === entry.lastDay && entry.end.day === day && to < from) {
        // The clocks went back meanwhile, so the end looks earlier.
        to = from + (Date.parse(entry.event.end) - Date.parse(entry.event.start)) / 60_000;
      }
      to = Math.min(Math.max(to, from + minMinutes), dayMinutes);
      from = Math.min(from, dayMinutes - minMinutes);
      return { entry, from, to, column: 0, columns: 1 };
    })
    .sort((a, b) => a.from - b.from || b.to - a.to);

  let group: Box[] = [];
  let ends: number[] = []; // of the last box in each column
  const close = () => {
    group.forEach((b) => (b.columns = ends.length));
    group = [];
    ends = [];
  };
  for (const box of boxes) {
    if (ends.every((end) => end <= box.from)) {
      close();
    }
    const free = ends.findIndex((end) => end <= box.from);
    box.column = free === -1 ? ends.length : free;
    ends[box.column] = box.to;
    group.push(box);
  }
  close();
  return boxes;
}

// --- rows of days ----------------------------------------------------------------

export type Bar = {
  entry: Entry;
  /** Positions in the row of days, both included. */
  first: number;
  last: number;
  lane: number;
  /** It goes on before or after the row. */
  before: boolean;
  after: boolean;
};

/**
 * Puts events into lanes below a row of days, long ones first. Short events
 * take the day they start on.
 */
export function layoutRow(entries: Entry[], days: Day[]): Bar[] {
  const end = days.length - 1;
  const bars = entries
    .map((entry): Bar => {
      const last = entry.long ? entry.lastDay : entry.firstDay;
      const [from, to] = [daysBetween(days[0], entry.firstDay), daysBetween(days[0], last)];
      return { entry, first: Math.max(from, 0), last: Math.min(to, end), lane: 0, before: from < 0, after: to > end };
    })
    .filter((b) => b.first <= b.last)
    .sort(
      (a, b) =>
        // What is being moved must stay in view.
        Number(!!b.entry.pending) - Number(!!a.entry.pending) ||
        a.first - b.first ||
        Number(b.entry.long) - Number(a.entry.long) ||
        (a.entry.long ? b.last - a.last : a.entry.start.minutes - b.entry.start.minutes),
    );
  const busyUntil: number[] = [];
  for (const bar of bars) {
    const free = busyUntil.findIndex((last) => last < bar.first);
    bar.lane = free === -1 ? busyUntil.length : free;
    busyUntil[bar.lane] = bar.last;
  }
  return bars;
}

/**
 * Leaves out what does not fit into this many lanes. more tells for each day
 * how many events are missing there; the last lane is free for that number.
 */
export function limitLanes(bars: Bar[], lanes: number, days: number): { visible: Bar[]; more: number[] } {
  const more = Array<number>(days).fill(0);
  const cover = (bar: Bar, f: (day: number) => void) => {
    for (let day = bar.first; day <= bar.last; day++) {
      f(day);
    }
  };
  const tooMany = Array<boolean>(days).fill(false);
  bars.filter((b) => b.lane >= lanes).forEach((b) => cover(b, (day) => (tooMany[day] = true)));
  const visible = bars.filter((bar) => {
    let fits = bar.lane < lanes;
    if (bar.lane === lanes - 1) {
      cover(bar, (day) => (fits &&= !tooMany[day]));
    }
    if (!fits) {
      cover(bar, (day) => more[day]++);
    }
    return fits;
  });
  return { visible, more };
}

/** The events of one day in the list, long ones on each of their days. */
export function eventsOn(entries: Entry[], day: Day, firstShown: Day): Entry[] {
  return entries
    .filter((e) =>
      e.long ? e.firstDay <= day && e.lastDay >= day : e.firstDay === day || (day === firstShown && e.firstDay < day && e.lastDay >= day),
    )
    .sort(
      (a, b) =>
        Number(b.long) - Number(a.long) ||
        a.firstDay.localeCompare(b.firstDay) ||
        a.start.minutes - b.start.minutes,
    );
}
