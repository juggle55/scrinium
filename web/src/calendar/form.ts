// What the form for events works with, without React.

import type { CalendarEventDetails, EventFields, EventRepeat, EventTimes, MonthlyRepeat, NewEvent, Participant, RepeatUnit } from "../api";
import { addDays, daysBetween, isDay, weekday, type Day } from "./dates.ts";
import type { Draft } from "./move.ts";
import { parseRule, type Rule } from "./words.ts";

/** The form as the user sees it. */
export type Values = {
  title: string;
  calendarId: number;
  allDay: boolean;
  startDay: Day;
  /** Like 09:30. They stay while allDay is set. */
  startTime: string;
  /** For whole days, the last one. */
  endDay: Day;
  endTime: string;
  timeZone: string;
  location: string;
  description: string;
  /** "keep" is a repetition that the form cannot show. */
  unit: RepeatUnit | "keep";
  interval: number;
  /** From Monday (0) to Sunday (6). */
  weekdays: number[];
  monthly: MonthlyRepeat;
  ends: "never" | "until" | "count";
  until: Day;
  count: number;
  /** Seconds before the start. "keep" are reminders that the form cannot show. */
  reminder: number | "none" | "keep";
  /** Everyone but the organizer. */
  people: Participant[];
  /** The address to invite from, 0 if nobody has chosen one yet. */
  senderId: number;
};

/** The fields about repeating, for tasks, too. */
export type RepeatValues = Pick<Values, "startDay" | "unit" | "interval" | "weekdays" | "monthly" | "ends" | "until" | "count">;

/** The zone of an event that only the event itself describes. */
export const ownZone = "own";

export const minutesOf = (time: string) => Number(time.slice(0, 2)) * 60 + Number(time.slice(3, 5));
/** 570 becomes 09:30. */
export const toTime = (minutes: number) =>
  `${String(Math.floor(minutes / 60)).padStart(2, "0")}:${String(minutes % 60).padStart(2, "0")}`;

export const noRepeat = (day: Day) => ({
  unit: "" as const,
  interval: 1,
  weekdays: [weekday(day) - 1],
  monthly: "date" as const,
  ends: "never" as const,
  until: addDays(day, 28),
  count: 10,
});

/** A new event of one hour, from this minute of the day on. */
export function newValues(day: Day, minutes: number, timeZone: string, calendarId: number): Values {
  const [startDay, start] = minutes >= 1440 ? [addDays(day, 1), minutes - 1440] : [day, minutes];
  const end = start + 60;
  return {
    title: "",
    calendarId,
    allDay: false,
    startDay,
    startTime: toTime(start),
    endDay: end >= 1440 ? addDays(startDay, 1) : startDay,
    endTime: toTime(end % 1440),
    timeZone,
    location: "",
    description: "",
    ...noRepeat(startDay),
    reminder: "none",
    people: [],
    senderId: 0,
  };
}

/** A new event at a time that was pulled. */
export const draftValues = (v: Values, { start, end, allDay }: Draft): Values => ({
  ...v,
  allDay,
  startDay: start.day,
  endDay: end.day,
  ...(!allDay && { startTime: toTime(start.minutes), endTime: toTime(end.minutes) }),
  ...noRepeat(start.day),
});

/** The event as it is. userZone is for dates in rules of events without a zone. */
export function toValues(e: CalendarEventDetails, userZone: string): Values {
  const { allDay, start, end, timeZone } = e.times;
  const startDay = start.slice(0, 10);
  const times = allDay
    ? { startTime: "09:00", endDay: addDays(end, -1), endTime: "10:00", timeZone: userZone }
    : { startTime: start.slice(11), endDay: end.slice(0, 10), endTime: end.slice(11), timeZone };
  const [first] = e.reminders;
  return {
    title: e.title,
    calendarId: e.calendarId,
    allDay,
    startDay,
    ...times,
    location: e.location,
    description: e.description,
    ...noRepeat(startDay),
    ...(e.repeats && toRepeat(e.recurrence, startDay, allDay || !timeZone || timeZone === ownZone ? userZone : timeZone)),
    reminder: !first ? "none" : e.reminders.length > 1 || first.at ? "keep" : first.secondsBefore,
    people: e.attendees
      .filter((a) => a.addr && a.addr.toLowerCase() !== e.organizer?.addr.toLowerCase())
      .map(({ name, addr, optional }) => ({ name, addr, optional })),
    senderId: e.senderId,
  };
}

/** The ways an event can repeat every month, if it starts on this day. */
export function monthlyChoices(day: Day): MonthlyRepeat[] {
  const last = addDays(day, 7).slice(0, 7) !== day.slice(0, 7);
  return ["date", ...(position(day) < 5 ? (["weekday"] as const) : []), ...(last ? (["lastWeekday"] as const) : [])];
}

/** 2 for the second Friday of a month. */
export const position = (day: Day) => Math.floor((Number(day.slice(8)) - 1) / 7) + 1;

/** Fills the form from a rule, or says "keep" if that would change it. */
export function toRepeat(recurrence: string, start: Day, zone: string): Partial<Values> {
  const rule = parseRule(recurrence, zone, (day) => day);
  const keep = { unit: "keep" } as const;
  if (!rule || rule.interval > 999 || (rule.count ?? 0) > 999) {
    return keep;
  }
  const common = {
    interval: rule.interval,
    ...(rule.count ? { ends: "count" as const, count: rule.count } : rule.until ? { ends: "until" as const, until: rule.until } : {}),
  };
  const today = weekday(start) - 1;
  const days = rule.weekdays === "workdays" ? [{ day: 0 }, { day: 1 }, { day: 2 }, { day: 3 }, { day: 4 }] : rule.weekdays;
  // Every day on Tuesdays is every week on Tuesday.
  switch (rule.unit === "day" && days && rule.interval === 1 ? "week" : rule.unit) {
    case "day":
      return days || rule.months || rule.dates ? keep : { unit: "day", ...common };
    case "week":
      return rule.months ? keep : { unit: "week", ...common, weekdays: days?.map((d) => d.day) ?? [today] };
    case "month": {
      const [only] = days ?? [];
      let monthly: MonthlyRepeat = "date";
      if (only) {
        monthly = only.position === -1 ? "lastWeekday" : "weekday";
        if (days!.length > 1 || only.day !== today || (only.position !== -1 && only.position !== position(start))) {
          return keep;
        }
      } else if (rule.dates && (rule.dates.length > 1 || rule.dates[0] !== Number(start.slice(8)))) {
        return keep;
      }
      return rule.months || !monthlyChoices(start).includes(monthly) ? keep : { unit: "month", ...common, monthly };
    }
    case "year": {
      const sameMonth = !rule.months || (rule.months.length === 1 && rule.months[0] === Number(start.slice(5, 7)));
      const sameDate = !rule.dates || (rule.dates.length === 1 && rule.dates[0] === Number(start.slice(8)));
      // Only a month without a day means every day of it.
      return days || !sameMonth || !sameDate ? keep : { unit: "year", ...common };
    }
    default:
      return keep;
  }
}

/** The repetition for a sentence, or nothing for "keep". */
export function toRule(v: RepeatValues, formatDay: (day: Day) => string): Rule | undefined {
  if (v.unit === "keep" || v.unit === "") {
    return undefined;
  }
  const rule: Rule = { unit: v.unit, interval: v.interval };
  const day = weekday(v.startDay) - 1;
  if (v.unit === "week") {
    const days = [...v.weekdays].sort();
    rule.weekdays = days.join() === "0,1,2,3,4" ? "workdays" : days.map((day) => ({ day }));
  } else if (v.unit === "month" && v.monthly === "date") {
    rule.dates = [Number(v.startDay.slice(8))];
  } else if (v.unit === "month") {
    rule.weekdays = [{ day, position: v.monthly === "lastWeekday" ? -1 : (position(v.startDay) as 1 | 2 | 3 | 4) }];
  }
  if (v.ends === "count") {
    rule.count = v.count;
  } else if (v.ends === "until" && isDay(v.until)) {
    rule.until = formatDay(v.until);
  }
  return rule;
}

/** Changes the start and lets everything follow that depends on it. */
export function moveStart(v: Values, startDay: Day, startTime: string): Values {
  if (!isDay(startDay) || !/^\d\d:\d\d$/.test(startTime)) {
    return v; // the user is still typing
  }
  const length = daysBetween(v.startDay, v.endDay) * 1440 + minutesOf(v.endTime) - minutesOf(v.startTime);
  const end = minutesOf(startTime) + Math.max(0, length);
  const [before, after] = [weekday(v.startDay) - 1, weekday(startDay) - 1];
  const weekdays = v.weekdays.includes(before) ? [...new Set(v.weekdays.map((d) => (d === before ? after : d)))] : v.weekdays;
  return {
    ...v,
    startDay,
    startTime,
    endDay: v.allDay ? addDays(startDay, Math.max(0, daysBetween(v.startDay, v.endDay))) : addDays(startDay, Math.floor(end / 1440)),
    endTime: v.allDay ? v.endTime : toTime(end % 1440),
    weekdays,
    monthly: monthlyChoices(startDay).includes(v.monthly) ? v.monthly : "date",
  };
}

const toTimes = (v: Values): EventTimes =>
  v.allDay
    ? { allDay: true, start: v.startDay, end: addDays(v.endDay, 1), timeZone: "" }
    : { allDay: false, start: `${v.startDay}T${v.startTime}`, end: `${v.endDay}T${v.endTime}`, timeZone: v.timeZone };

export const toEventRepeat = (v: RepeatValues): EventRepeat => ({
  unit: v.unit === "keep" ? "" : v.unit,
  interval: v.interval,
  weekdays: v.weekdays,
  monthly: v.monthly,
  count: v.ends === "count" ? v.count : 0,
  until: v.ends === "until" ? v.until : "",
});

const toReminder = (v: Values) => ({ secondsBefore: typeof v.reminder === "number" ? v.reminder : null });

/** Everything, for a new event. */
export const toNewEvent = (v: Values): NewEvent => ({
  calendarId: v.calendarId,
  title: v.title,
  location: v.location,
  description: v.description,
  times: toTimes(v),
  repeat: toEventRepeat(v),
  reminder: toReminder(v),
  attendees: v.people,
  senderId: v.senderId,
  notify: "",
});

/** Only what differs, so that everything else of the event stays as it is. */
export function changes(before: Values, now: Values): Partial<EventFields & { calendarId: number; senderId: number }> {
  const out: Partial<EventFields & { calendarId: number; senderId: number }> = {};
  for (const key of ["title", "location", "description"] as const) {
    if (before[key].trim() !== now[key].trim()) {
      out[key] = now[key];
    }
  }
  if (before.calendarId !== now.calendarId) {
    out.calendarId = now.calendarId;
  }
  const same = (f: (v: Values) => unknown) => JSON.stringify(f(before)) === JSON.stringify(f(now));
  if (!same(toTimes)) {
    out.times = toTimes(now);
  }
  // Many rules name the day they start on, so they follow it.
  const repeats = now.unit !== "" && before.startDay !== now.startDay;
  if (now.unit !== "keep" && (repeats || !same((v) => visibleRepeat(v)))) {
    out.repeat = toEventRepeat(now);
  }
  if (before.reminder !== now.reminder && now.reminder !== "keep") {
    out.reminder = toReminder(now);
  }
  if (!same((v) => [v.people, v.people.length > 0 && v.senderId])) {
    out.attendees = now.people;
    out.senderId = now.senderId;
  }
  return out;
}

/** Whether participants might have to hear of a change. The server knows for sure. */
export const concernsOthers = (before: Values, now: Values): boolean =>
  before.people.length + now.people.length > 0 && Object.keys(changes(before, now)).some((key) => key !== "reminder" && key !== "calendarId");

/** Without the fields that have no meaning for the chosen repetition. */
export const visibleRepeat = (v: RepeatValues) =>
  v.unit === "keep" || v.unit === ""
    ? v.unit
    : {
        ...toEventRepeat(v),
        weekdays: v.unit === "week" ? [...v.weekdays].sort() : [],
        monthly: v.unit === "month" ? v.monthly : "",
      };

export const isDirty = (before: Values, now: Values) => Object.keys(changes(before, now)).length > 0;
