// Repetitions, reminders, links and colours, without React.

import { t } from "../i18n/index.ts";
import { isDay, wall } from "./dates.ts";

/** A repetition that fits into a sentence. The languages turn it into words. */
export type Rule = {
  unit: "hour" | "day" | "week" | "month" | "year";
  /** 2 means every second one. */
  interval: number;
  /** From Monday (0) to Sunday (6). In months, with the position of that day. */
  weekdays?: "workdays" | { day: number; position?: Position }[];
  /** Days of the month, -1 for the last one. */
  dates?: number[];
  /** 1 to 12 */
  months?: number[];
  count?: number;
  /** The last day, formatted. */
  until?: string;
};
export type Position = 1 | 2 | 3 | 4 | 5 | -1 | -2;

const units: Record<string, Rule["unit"]> = { HOURLY: "hour", DAILY: "day", WEEKLY: "week", MONTHLY: "month", YEARLY: "year" };
const weekdays = ["MO", "TU", "WE", "TH", "FR", "SA", "SU"];
const isPosition = (n: number): n is Position => [1, 2, 3, 4, 5, -1, -2].includes(n);
const between = (from: number, to: number) => (n: number) => Number.isInteger(n) && n >= from && n <= to;

/**
 * An RRULE in words. Rules that are too unusual for a short sentence only say
 * that the event repeats, because a wrong sentence would be worse.
 */
export const describeRule = (rule: string, zone: string, formatDay: (day: string) => string): string =>
  sayRule(parseRule(rule, zone, formatDay));

const weekdayKeys = ["mon", "tue", "wed", "thu", "fri", "sat", "sun"];
const positionKeys: Record<Position, string> = { 1: "first", 2: "second", 3: "third", 4: "fourth", 5: "fifth", [-1]: "last", [-2]: "secondToLast" };

/** For example "the last Friday". */
export const nthWeekday = (position: Position, day: number) =>
  t.event.rule.nthWeekday({ position: positionKeys[position], weekday: weekdayKeys[day] });

/** Puts the sentence together from the texts under event.rule. */
export function sayRule(rule: Rule | undefined): string {
  const words = t.event.rule;
  if (!rule) {
    return words.unusual;
  }
  const { unit, interval, weekdays: days, dates, months, count: times, until } = rule;
  const list = (items: string[]) =>
    items.reduce((first, last, i) => (i < items.length - 1 ? words.listComma : words.listAnd)({ first, last }));
  let text = words.every({ interval, unit });
  if (days === "workdays") {
    text = words.workdays({ interval, every: text });
  } else if (days?.length === 1 && !days[0].position) {
    text = words.onWeekday({ interval, unit, every: text, day: words.weekday({ weekday: weekdayKeys[days[0].day] }) });
  } else if (days) {
    const names = days.map((d) => (d.position ? nthWeekday(d.position, d.day) : words.weekday({ weekday: weekdayKeys[d.day] })));
    text = words.onDays({ every: text, days: list(names) });
  }
  if (dates) {
    text = words.onDays({ every: text, days: list(dates.map((d) => (d === -1 ? words.lastDate : words.date({ date: String(d) })))) });
  }
  if (months) {
    // "24 December" in one language is "day 24 of December" in another.
    const after = dates && dates.at(-1) !== -1 && months.length === 1 ? "date" : days || dates ? "days" : "nothing";
    text = words.inMonths({ every: text, after, months: list(months.map((m) => words.month({ month: String(m) }))) });
  }
  if (times) {
    text = words.times({ every: text, n: times });
  }
  return until ? words.until({ every: text, day: until }) : text;
}

export function parseRule(text: string, zone: string, formatDay: (day: string) => string): Rule | undefined {
  const parts = new Map<string, string>();
  for (const part of text.toUpperCase().split(";").filter(Boolean)) {
    const [name, value] = part.split("=");
    if (!value || parts.has(name)) {
      return undefined;
    }
    parts.set(name, value.trim());
  }
  const take = (name: string) => {
    const value = parts.get(name);
    parts.delete(name);
    return value;
  };

  const unit = units[take("FREQ") ?? ""];
  const interval = Number(take("INTERVAL") ?? 1);
  take("WKST");
  if (!unit || !Number.isInteger(interval) || interval < 1) {
    return undefined;
  }
  const rule: Rule = { unit, interval };

  rule.months = take("BYMONTH")?.split(",").map(Number);
  if (rule.months && !rule.months.every(between(1, 12))) {
    return undefined;
  }
  const inMonth = unit === "month" || (unit === "year" && !!rule.months);

  let byDay = take("BYDAY")?.split(",");
  const position = take("BYSETPOS");
  if (position) {
    if (byDay?.length !== 1 || unit !== "month") {
      return undefined;
    }
    byDay = [position + byDay[0]];
  }
  if (byDay) {
    const days = byDay.map((d) => {
      const m = /^([+-]?\d+)?(MO|TU|WE|TH|FR|SA|SU)$/.exec(d);
      return { day: weekdays.indexOf(m?.[2] ?? ""), position: m?.[1] ? Number(m[1]) : undefined };
    });
    if (days.some((d) => d.day < 0)) {
      return undefined;
    }
    if (inMonth) {
      const numbered = days.flatMap(({ day, position = 0 }) => (isPosition(position) ? [{ day, position }] : []));
      if (numbered.length < days.length) {
        return undefined;
      }
      rule.weekdays = numbered;
    } else if ((unit === "week" || unit === "day") && days.every((d) => d.position === undefined)) {
      const all = weekdays.flatMap((_, day) => (days.some((d) => d.day === day) ? [{ day }] : []));
      rule.weekdays = all.length === 5 && all[4].day === 4 ? "workdays" : all;
    } else {
      return undefined;
    }
  }

  rule.dates = take("BYMONTHDAY")?.split(",").map(Number);
  if (rule.dates && (byDay || !inMonth || !rule.dates.every((d) => d === -1 || between(1, 31)(d)))) {
    return undefined;
  }

  const count = take("COUNT");
  const until = take("UNTIL");
  if (parts.size > 0) {
    return undefined; // something we did not look at
  }
  if (count) {
    rule.count = Number(count);
    return between(1, Infinity)(rule.count) ? rule : undefined;
  }
  if (until) {
    const m = /^(\d{4})(\d\d)(\d\d)(?:T(\d\d)(\d\d)(\d\d)(Z)?)?$/.exec(until);
    let day = m ? `${m[1]}-${m[2]}-${m[3]}` : "";
    if (m?.[7] && isDay(day)) {
      day = wall(Date.parse(`${day}T${m[4]}:${m[5]}:${m[6]}Z`), zone).day;
    }
    if (isDay(day)) {
      rule.until = formatDay(day);
    }
  }
  return rule;
}

const sizes = [[10080, "week"], [1440, "day"], [60, "hour"], [1, "minute"]] as const;

/** For example "15 minutes before". */
export function describeReminder(secondsBefore: number): string {
  const minutes = Math.round(Math.abs(secondsBefore) / 60);
  const [size, unit] = sizes.find(([size]) => minutes % size === 0)!;
  return t.event.reminder({ n: minutes / size, unit, when: secondsBefore > 0 ? "before" : "after" });
}

// --- links -----------------------------------------------------------------------

export type TextPart = { text: string; href?: string };

/** Longer ones stay text, because trimming them would take too long. */
const maxLink = 2000;

/** Finds links in plain text. Everything that is not http, https or mailto stays text. */
export function findLinks(text: string): TextPart[] {
  const parts: TextPart[] = [];
  let done = 0;
  for (const match of text.matchAll(/(?<![\p{L}\p{N}])(?:https?:\/\/|mailto:)[^\s<>"]+/giu)) {
    if (match[0].length > maxLink) {
      continue;
    }
    // What usually belongs to the sentence, not to the address.
    let link = match[0].replace(/[.,;:!?'*]+$/, "");
    while (/[)\]]$/.test(link) && count(link, link.at(-1)!) > count(link, link.at(-1) === ")" ? "(" : "[")) {
      link = link.slice(0, -1).replace(/[.,;:!?'*]+$/, "");
    }
    if (!URL.canParse(link) || !["http:", "https:", "mailto:"].includes(new URL(link).protocol)) {
      continue;
    }
    if (match.index > done) {
      parts.push({ text: text.slice(done, match.index) });
    }
    parts.push({ text: link, href: new URL(link).href });
    done = match.index + link.length;
  }
  if (done < text.length) {
    parts.push({ text: text.slice(done) });
  }
  return parts;
}

const count = (text: string, char: string) => text.split(char).length - 1;

// --- colours -----------------------------------------------------------------------

/** For calendars without a colour. */
const defaultColor = "#1f4e79";

/**
 * The colour of a calendar and the better readable of black and white on it.
 * Transparency is dropped, because it would make the contrast depend on what
 * is behind.
 */
export function colors(color: string): { backgroundColor: string; color: string } {
  const backgroundColor = /^#[0-9a-f]{6}([0-9a-f]{2})?$/i.test(color) ? color.slice(0, 7) : defaultColor;
  return { backgroundColor, color: luminance(backgroundColor) > 0.179 ? "#000000" : "#ffffff" };
}

/** As WCAG defines it. */
export function luminance(color: string): number {
  const [r, g, b] = [1, 3, 5].map((i) => {
    const c = parseInt(color.slice(i, i + 2), 16) / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}
