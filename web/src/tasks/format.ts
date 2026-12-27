import type { Task } from "../apiTypes.ts";
import { today, wall } from "../calendar/dates.ts";
import { formatDay, formatTime } from "../calendar/format.ts";

/** When a task is due, short: "Mon 28 Dec, 18:00". The year is there if it is another one. */
export function shortDue({ due, allDay }: Pick<Task, "due" | "allDay">, zone: string): string {
  const on = allDay ? due : wall(Date.parse(due), zone).day;
  const thisYear = on.slice(0, 4) === today(Date.now(), zone).slice(0, 4);
  const day = formatDay(on, { weekday: "short", day: "numeric", month: "short", ...(!thisYear && { year: "numeric" }) });
  return allDay ? day : `${day}, ${formatTime(due, zone)}`;
}
