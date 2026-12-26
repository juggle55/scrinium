// What the form for tasks works with, without React.

import type { NewTask, TaskChange, TaskDetails, TaskDue, TaskPriority } from "../apiTypes.ts";
import type { Day } from "../calendar/dates.ts";
import { noRepeat, toEventRepeat, toRepeat, visibleRepeat, type RepeatValues } from "../calendar/form.ts";

/** The form as the user sees it. startDay is when it is due, as the name of the shared fields says. */
export type Values = RepeatValues & {
  title: string;
  notes: string;
  url: string;
  listId: number;
  /** 0 if it belongs to no other task. */
  parentId: number;
  priority: TaskPriority;
  /** Without it, the day and the time only wait. */
  hasDue: boolean;
  allDay: boolean;
  /** Like 09:30. */
  time: string;
  timeZone: string;
  /** Seconds before it is due. "keep" are reminders that the form cannot show. */
  reminder: number | "none" | "keep";
};

export function newValues(listId: number, today: Day, timeZone: string, known: Partial<Pick<Values, "title" | "url" | "hasDue" | "startDay" | "parentId">> = {}): Values {
  const startDay = known.startDay ?? today;
  return { title: "", notes: "", url: "", listId, parentId: 0, priority: "", hasDue: false, allDay: true, time: "09:00", timeZone, reminder: "none", ...noRepeat(startDay), ...known, startDay };
}

/** The task as it is. today is what the field for the day begins with if there is no due date. */
export function toValues(x: TaskDetails, today: Day, userZone: string): Values {
  const { at, allDay, timeZone } = x.when;
  const startDay = at ? at.slice(0, 10) : today;
  const [first] = x.reminders;
  return {
    title: x.title,
    notes: x.notes,
    url: x.url,
    listId: x.listId,
    parentId: x.parentId,
    priority: x.priority,
    hasDue: !!at,
    allDay: !at || allDay,
    time: at && !allDay ? at.slice(11, 16) : "09:00",
    timeZone: at && !allDay ? timeZone : userZone,
    reminder: !first ? "none" : x.reminders.length > 1 || first.at ? "keep" : first.secondsBefore,
    startDay,
    ...noRepeat(startDay),
    ...(x.recurrence && toRepeat(x.recurrence, startDay, userZone)),
  };
}

const toDue = (v: Values): TaskDue =>
  !v.hasDue ? { at: "", allDay: false, timeZone: "" } : v.allDay ? { at: v.startDay, allDay: true, timeZone: "" } : { at: `${v.startDay}T${v.time}`, allDay: false, timeZone: v.timeZone };

const toReminder = (v: Values) => ({ secondsBefore: typeof v.reminder === "number" ? v.reminder : null });

/** What the date makes possible: without one, nothing repeats or reminds. */
export const settled = (v: Values): Values => (v.hasDue ? v : { ...v, unit: "", reminder: "none" });

/** Everything, for a new task. */
export function toNewTask(values: Values): Partial<NewTask> {
  const v = settled(values);
  return {
    listId: v.listId,
    title: v.title,
    ...(v.notes.trim() && { notes: v.notes }),
    ...(v.url && { url: v.url }),
    ...(v.priority && { priority: v.priority }),
    ...(v.parentId && { parentId: v.parentId }),
    ...(v.hasDue && { due: toDue(v) }),
    ...(v.unit && v.unit !== "keep" && { repeat: toEventRepeat(v) }),
    ...(typeof v.reminder === "number" && { reminder: toReminder(v) }),
  };
}

/** Only what differs, so that everything else of the task stays as it is. */
export function changes(before: Values, values: Values): Partial<TaskChange> {
  const now = settled(values);
  const out: Partial<TaskChange> = {};
  for (const key of ["title", "notes", "url"] as const) {
    if (before[key].trim() !== now[key].trim()) {
      out[key] = now[key].trim();
    }
  }
  const same = (f: (v: Values) => unknown) => JSON.stringify(f(before)) === JSON.stringify(f(now));
  if (before.priority !== now.priority) {
    out.priority = now.priority;
  }
  if (before.listId !== now.listId) {
    out.listId = now.listId; // there it belongs to no other task
  } else if (before.parentId !== now.parentId) {
    out.parentId = now.parentId;
  }
  if (!same(toDue)) {
    out.due = toDue(now);
  }
  // Another day of the week only puts this one off. "On the 12th" is about the day itself.
  const named = (v: Values) => [visibleRepeat(v), (v.unit === "month" || v.unit === "year") && v.startDay];
  if (now.unit !== "keep" && !same(named)) {
    out.repeat = toEventRepeat(now);
  }
  if (before.reminder !== now.reminder && now.reminder !== "keep") {
    out.reminder = toReminder(now);
  }
  return out;
}

export const isDirty = (before: Values, now: Values) => Object.keys(changes(before, now)).length > 0;
