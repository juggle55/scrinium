// Which tasks a page shows, and in which order, without React.

import type { Task, TaskList } from "../apiTypes.ts";
import { addDays, wall, type Day } from "../calendar/dates.ts";

/** What the page shows: tasks of all lists by when they are due, or one list by its id. */
export type TaskView = "today" | "soon" | "all" | "done" | number;

const named = ["today", "soon", "all", "done"] as const;

/** How many days "soon" has, from tomorrow on. */
export const soonDays = 14;

export const viewPath = (view: TaskView) => (typeof view === "number" ? `/tasks/list/${view}` : `/tasks/${view}`);
export const taskPath = (view: TaskView, id: number) => `${viewPath(view)}/t/${id}`;

/** Everything unknown shows today. */
export function readTasks(address: string): { view: TaskView; task?: number } {
  const [, name, list, task] = /^\/tasks(?:\/(\w+))?(?:\/(\d+))?(?:\/t\/(\d+))?\/?$/.exec(address) ?? [];
  const view = name === "list" && list ? Number(list) : (named.find((n) => n === name) ?? "today");
  return { view, ...(task && { task: Number(task) }) };
}

/** The day a task is due for someone in this zone, or undefined. */
export const dueDay = ({ due, allDay }: Task, zone: string): Day | undefined => (due ? (allDay ? due : wall(Date.parse(due), zone).day) : undefined);

export function isOverdue(task: Task, now: number, zone: string): boolean {
  const day = dueDay(task, zone);
  return !task.done && !!day && (task.allDay ? day < wall(now, zone).day : Date.parse(task.due) < now);
}

/** What the lists have that the user has not hidden. */
export function ofShownLists(tasks: Task[], lists: TaskList[]): Task[] {
  const shown = new Set(lists.filter((l) => !l.hidden).map((l) => l.id));
  return tasks.filter((x) => shown.has(x.listId));
}

export type Group = {
  /** A heading, or a day. The only group of a list has none. */
  kind: "overdue" | "today" | "day" | "later" | "noDate" | "all";
  day?: Day;
  rows: Row[];
};
export type Row = {
  task: Task;
  /** It is right below the task that it belongs to. */
  below: boolean;
};

/** Puts what belongs to a task right below it. Deeper ones are on the same level, and what has lost its task is on the first. */
export function asTree(tasks: Task[]): Row[] {
  const children = new Map<number, Task[]>();
  const ids = new Set(tasks.map((x) => x.id));
  for (const x of tasks) {
    const parent = ids.has(x.parentId) && x.parentId !== x.id ? x.parentId : 0;
    children.set(parent, [...(children.get(parent) ?? []), x]);
  }
  const rows: Row[] = [];
  const seen = new Set<number>();
  const add = (x: Task, below: boolean) => {
    if (!seen.has(x.id)) {
      seen.add(x.id);
      rows.push({ task: x, below });
      children.get(x.id)?.forEach((child) => add(child, true));
    }
  };
  children.get(0)?.forEach((x) => add(x, false));
  tasks.forEach((x) => add(x, false)); // other programs may have written a circle
  return rows;
}

/** The tasks of a view, in the order of the server: the most urgent first. */
export function groupsOf(view: TaskView, tasks: Task[], now: number, zone: string): Group[] {
  const flat = (list: Task[]) => list.map((task) => ({ task, below: false }));
  if (typeof view === "number") {
    return [{ kind: "all", rows: asTree(tasks.filter((x) => x.listId === view)) }];
  }
  if (view === "done") {
    return [{ kind: "all", rows: flat(tasks) }];
  }
  const today = wall(now, zone).day;
  const last = addDays(today, view === "soon" ? soonDays : 6);
  const groups: Group[] = [];
  const put = (kind: Group["kind"], task: Task, day?: Day) => {
    const group = groups.find((g) => g.kind === kind && g.day === day);
    if (group) {
      group.rows.push({ task, below: false });
    } else {
      groups.push({ kind, day, rows: [{ task, below: false }] });
    }
  };
  for (const x of tasks) {
    const day = dueDay(x, zone);
    if (!day) {
      if (view === "all") {
        put("noDate", x);
      }
    } else if (day <= today) {
      if (view !== "soon") {
        put(day < today ? "overdue" : "today", x);
      }
    } else if (view !== "today") {
      if (day <= last) {
        put("day", x, day);
      } else if (view === "all") {
        put("later", x);
      }
    }
  }
  return groups;
}

/** How many tasks wait today, also those that are overdue. */
export const waitingToday = (tasks: Task[], now: number, zone: string) => groupsOf("today", tasks, now, zone).reduce((n, g) => n + g.rows.length, 0);
