import { locale } from "./i18n/index.ts";

/** The date and time of something. */
export const dateTime = (iso: string) =>
  new Date(iso).toLocaleString(locale, { dateStyle: "medium", timeStyle: "short" });

/** Of something to come, with the day of the week, because that is what people think of. */
export const pickedTime = (time: Date | string) =>
  new Date(time).toLocaleString(locale, { weekday: "short", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });

/** The same with seconds, where the exact time matters. */
export const fullDate = (iso: string) => new Date(iso).toLocaleDateString(locale, { dateStyle: "medium" });
export const fullDateTime = (iso: string) => new Date(iso).toLocaleString(locale);

const time = (date: Date) => date.toLocaleTimeString(locale, { hour: "2-digit", minute: "2-digit" });

/** How many days ago something was, by the calendar. */
function daysAgo(date: Date, now: Date): number {
  const day = (d: Date) => Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()) / 86_400_000;
  return day(now) - day(date);
}

/** "Today" or "Yesterday", as the browser says it in this language. */
function relativeDay(days: number): string {
  const text = new Intl.RelativeTimeFormat(locale, { numeric: "auto" }).format(-days, "day");
  return text.charAt(0).toLocaleUpperCase(locale) + text.slice(1);
}

/** The time for today, then yesterday, the day of the week, and the date; the year only if it is another. */
export function shortDate(iso: string, now = new Date()): string {
  const date = new Date(iso);
  const days = daysAgo(date, now);
  if (days === 0) {
    return time(date);
  }
  if (days === 1) {
    return relativeDay(days);
  }
  if (days > 1 && days < 7) {
    return date.toLocaleDateString(locale, { weekday: "short" });
  }
  return date.toLocaleDateString(locale, {
    day: "numeric",
    month: "short",
    year: date.getFullYear() === now.getFullYear() ? undefined : "numeric",
  });
}

/** For an open message: "Today, 08:15", and the date for all but today and yesterday. */
export function longDate(iso: string, now = new Date()): string {
  const date = new Date(iso);
  const days = daysAgo(date, now);
  return days === 0 || days === 1 ? `${relativeDay(days)}, ${time(date)}` : dateTime(iso);
}

/** Names in one sentence: "Ada, Bob and Cy". */
export const nameList = (names: string[]) => new Intl.ListFormat(locale, { type: "conjunction" }).format(names);
/** The same with "or" in it. */
export const oneOf = (names: string[]) => new Intl.ListFormat(locale, { type: "disjunction" }).format(names);

export function fileSize(bytes: number): string {
  if (bytes < 1000) {
    return `${bytes} B`;
  }
  const units = ["kB", "MB"];
  const large = bytes >= 999_500;
  return `${(bytes / (large ? 1e6 : 1e3)).toLocaleString(locale, { maximumFractionDigits: large ? 1 : 0 })} ${units[Number(large)]}`;
}
