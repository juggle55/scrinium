// Which events of today show next to the mail, without React.

import { addDays, today, type Day } from "./dates.ts";
import { eventsOn, type Entry } from "./layout.ts";

export type Today = {
  day: Day;
  /** Whole days first, then by their start. */
  events: { entry: Entry; over: boolean }[];
  /** Something still takes place today. */
  left: boolean;
  /** The first event of tomorrow, if nothing is left today. */
  next?: Entry;
};

/** Whether the user is there: cancelled and declined events still show, but nobody waits for them. */
const takesPlace = ({ event }: Entry) => !event.cancelled && !event.declined;

/** entries has to have those of today and of tomorrow. Others do not matter. */
export function eventsToday(entries: Entry[], now: number, timeZone: string): Today {
  const day = today(now, timeZone);
  // Whole days have no time, so they last until midnight wherever the user is.
  const events = eventsOn(entries, day, day).map((entry) => ({ entry, over: !entry.event.allDay && Date.parse(entry.event.end) <= now }));
  const left = events.some(({ entry, over }) => !over && takesPlace(entry));
  const tomorrow = addDays(day, 1);
  return { day, events, left, next: left ? undefined : eventsOn(entries, tomorrow, tomorrow).find(takesPlace) };
}
