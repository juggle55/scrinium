// All date arithmetic of the calendar, without React. Days are texts such as
// "2026-12-23": they have no time and no zone, so nothing can shift them.
// Moments are milliseconds, as from Date.now().

export type Day = string;

/** What a clock on the wall shows. */
export type Wall = { day: Day; minutes: number };

export type View = "month" | "week" | "day" | "list";

const dayLength = 86_400_000;
export const listDays = 30;

const toUTC = (day: Day) => Date.parse(`${day}T00:00:00Z`);
const fromUTC = (ms: number): Day => new Date(ms).toISOString().slice(0, 10);

export function isDay(text: string): boolean {
  return /^(19|2\d)\d\d-\d\d-\d\d$/.test(text) && !Number.isNaN(toUTC(text)) && fromUTC(toUTC(text)) === text;
}

export const addDays = (day: Day, n: number): Day => fromUTC(toUTC(day) + n * dayLength);
export const daysBetween = (a: Day, b: Day): number => Math.round((toUTC(b) - toUTC(a)) / dayLength);
export const daysFrom = (first: Day, count: number): Day[] => Array.from({ length: count }, (_, i) => addDays(first, i));
export const firstOfMonth = (day: Day): Day => `${day.slice(0, 7)}-01`;

/** The same day n months later, or the last one of a shorter month. */
export function addMonths(day: Day, n: number): Day {
  const months = Number(day.slice(0, 4)) * 12 + Number(day.slice(5, 7)) - 1 + n;
  const at = (month: number, date: number) => fromUTC(Date.UTC(Math.floor(month / 12), month % 12, date));
  const last = at(months + 1, 0);
  const wanted = `${last.slice(0, 7)}-${day.slice(8)}`;
  return wanted > last ? last : wanted;
}

/** 1 is Monday, 7 is Sunday. */
export const weekday = (day: Day): number => ((new Date(toUTC(day)).getUTCDay() + 6) % 7) + 1;

export const startOfWeek = (day: Day, first: number): Day => addDays(day, -((weekday(day) - first + 7) % 7));

/** The ISO 8601 number: week 1 has the first Thursday of the year. */
export function isoWeek(day: Day): number {
  const thursday = addDays(day, 4 - weekday(day));
  return Math.floor(daysBetween(`${thursday.slice(0, 4)}-01-01`, thursday) / 7) + 1;
}

/** The number for seven days, whichever day they start with. */
export const weekNumber = (days: Day[]): number => isoWeek(days.find((d) => weekday(d) === 4) ?? days[0]);

/** The first day of the week where this language is spoken. */
export function weekStart(language: string): number {
  try {
    const locale = new Intl.Locale(language) as Intl.Locale & {
      getWeekInfo?: () => { firstDay: number };
      weekInfo?: { firstDay: number };
    };
    return (locale.getWeekInfo?.() ?? locale.weekInfo)?.firstDay ?? 1;
  } catch {
    return 1;
  }
}

// --- time zones --------------------------------------------------------------

const clocks = new Map<string, Intl.DateTimeFormat>();

/** What a clock in the zone shows, written as if it were UTC. */
function shown(ms: number, zone: string): number {
  let clock = clocks.get(zone);
  if (!clock) {
    clock = new Intl.DateTimeFormat("en-US", {
      timeZone: zone,
      hourCycle: "h23",
      year: "numeric",
      month: "numeric",
      day: "numeric",
      hour: "numeric",
      minute: "numeric",
      second: "numeric",
    });
    clocks.set(zone, clock);
  }
  const p: Record<string, number> = {};
  for (const { type, value } of clock.formatToParts(ms)) {
    p[type] = Number(value);
  }
  return Date.UTC(p.year, p.month - 1, p.day, p.hour, p.minute, p.second);
}

export function wall(ms: number, zone: string): Wall {
  const local = shown(ms, zone);
  const day = fromUTC(local);
  return { day, minutes: Math.floor((local - toUTC(day)) / 60_000) };
}

/**
 * The moment when a day begins. That is not always midnight: in some places
 * the clocks jump from 0:00 to 1:00.
 */
export const startOfDay = (day: Day, zone: string): number => momentOf({ day, minutes: 0 }, zone);

/** The moment when a clock in the zone shows this. If it skips that time, the clock is as much later. */
export function momentOf({ day, minutes }: Wall, zone: string): number {
  const local = toUTC(day) + minutes * 60_000;
  const before = shown(local - dayLength, zone) - (local - dayLength);
  const after = shown(local + dayLength, zone) - (local + dayLength);
  const matches = [local - before, local - after].filter((ms) => shown(ms, zone) === local);
  return matches.length > 0 ? Math.min(...matches) : local - before;
}

/** The same clock some minutes later, also on other days. */
export function later({ day, minutes }: Wall, by: number): Wall {
  const all = minutes + by;
  return { day: addDays(day, Math.floor(all / 1440)), minutes: ((all % 1440) + 1440) % 1440 };
}

export const today = (now: number, zone: string): Day => wall(now, zone).day;

// --- views -------------------------------------------------------------------

/** The days a view shows. On phones, narrow, the week has three. */
export function visibleDays(view: View, day: Day, first: number, narrow: boolean): Day[] {
  switch (view) {
    case "month":
      return daysFrom(startOfWeek(firstOfMonth(day), first), 42);
    case "week":
      return narrow ? daysFrom(day, 3) : daysFrom(startOfWeek(day, first), 7);
    case "day":
      return [day];
    case "list":
      return daysFrom(day, listDays);
  }
}

/** Where "next" (1) and "previous" (-1) lead. */
export function move(view: View, day: Day, direction: 1 | -1, narrow: boolean): Day {
  switch (view) {
    case "month":
      return addMonths(day, direction);
    case "week":
      return addDays(day, direction * (narrow ? 3 : 7));
    case "day":
      return addDays(day, direction);
    case "list":
      return addDays(day, direction * listDays);
  }
}

// --- addresses ---------------------------------------------------------------

export const calendarPath = (view: View, day: Day) => `/calendar/${view}/${day}`;

/** What an address of the calendar shows. Without a view and a day, computers start with the week and phones with the list. */
export function readCalendar(address: string, present: Day, narrow: boolean): { view: View; day: Day; complete: boolean } {
  const [, view, day] = /^\/calendar\/(month|week|day|list)\/([\d-]+)\/?$/.exec(address) ?? [];
  return day && isDay(day) ? { view: view as View, day, complete: true } : { view: narrow ? "list" : "week", day: present, complete: false };
}

/** The days that belong to the period. The month also shows some of the months around it. */
export const ownDays = (view: View, day: Day, days: Day[]): Day[] => (view === "month" ? days.filter((d) => d.slice(0, 7) === day.slice(0, 7)) : days);

/** Where a new event goes: today if it is in view, otherwise the day that was chosen. */
export const dayForNew = (view: View, day: Day, days: Day[], present: Day): Day => (ownDays(view, day, days).includes(present) ? present : day);

/** Where a key leads in a month, or undefined for all other keys. */
export function stepDay(key: string, day: Day, first: number): Day | undefined {
  switch (key) {
    case "ArrowLeft":
      return addDays(day, -1);
    case "ArrowRight":
      return addDays(day, 1);
    case "ArrowUp":
      return addDays(day, -7);
    case "ArrowDown":
      return addDays(day, 7);
    case "Home":
      return startOfWeek(day, first);
    case "End":
      return addDays(startOfWeek(day, first), 6);
    case "PageUp":
      return addMonths(day, -1);
    case "PageDown":
      return addMonths(day, 1);
  }
}
