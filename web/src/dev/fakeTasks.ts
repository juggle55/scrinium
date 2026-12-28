// The part of the made-up API that has tasks, see fakeApi.ts.

import type {
  Calendar, CollectionOwner, DAVAccountStatus, EventRepeat, FoundTasks, LiveEvent, MessagePlace, NewCalendar, NewTask, RemovedTask, SavedTask, SearchRequest, ServerText, Task, TaskChange, TaskDetails, TaskDue, TaskFields, TaskList,
  TaskLists, TaskRefusal, TaskRemoval, Tasks,
} from "../apiTypes.ts";
import { addDays } from "../calendar/dates.ts";

export type MadeUpTask = {
  list: number;
  title: string;
  /** A day, or a time on the wall in Berlin. */
  due?: string;
  /** Its number in the list of tasks, from 1 on. */
  parent?: number;
  notes?: string;
  priority?: TaskDetails["priority"];
  /** An RRULE. Every week if it is done. */
  recurrence?: string;
  done?: string;
};

type Surroundings = {
  /** The lists, which are among the calendars. */
  lists: (Calendar & { owner?: CollectionOwner })[];
  /** Those that others share. */
  received: () => (Calendar & { owner?: CollectionOwner })[];
  many: number;
  statuses: () => DAVAccountStatus[];
  color: string;
  publish: (event: LiveEvent, data: unknown) => void;
  refused: (status: number, body: unknown) => unknown;
  /** From the clock on a wall to a time. */
  moment: (text: string, zone: string) => string;
  now: number;
};

export function fakeTasks(madeUp: MadeUpTask[], { lists, received, many, statuses, color, publish, refused, moment, now }: Surroundings) {
  const zone = "Europe/Berlin";
  const due = (when: TaskDue): Pick<TaskDetails, "due" | "allDay" | "when"> => ({ due: !when.at ? "" : when.allDay ? when.at : moment(when.at, when.timeZone), allDay: when.allDay, when });
  const dueAt = (at = "") => due({ at, allDay: at !== "" && !at.includes("T"), timeZone: at.includes("T") ? zone : "" });
  const task = ({ list, title, due, parent = 0, notes = "", priority = "", recurrence = "", done }: MadeUpTask, i: number): TaskDetails => ({
    id: i + 1, listId: list, parentId: parent, etag: "1", title, ...dueAt(due), priority, repeats: recurrence !== "", done: !!done, ...(done && { doneAt: done }), hasNotes: notes !== "", notes, url: "", recurrence, reminders: [],
  });
  const tasks = madeUp.map(task);
  for (let i = 0; i < many; i++) {
    tasks.push(task({ list: lists[0].id, title: `Number ${i + 1}` }, 1000 + i));
  }
  let before: TaskDetails[] = [];
  let version = 1;
  /** What another program changes right before the page does, so that the page cannot know. */
  let justBefore: { id: number; change: Partial<TaskDetails> } | undefined;
  const short = ({ notes: _, url: __, when: ___, recurrence: ____, reminders: _____, ...x }: TaskDetails): Task => x;
  const text = (code: ServerText[number]["code"], text: string) => [{ code, text }] as ServerText;
  const conflict = (current: TaskDetails | null) => refused(409, { error: text("taskConflict", "Someone else has changed it."), reason: current ? "changed" : "deleted", current } satisfies TaskRefusal);
  const all = () => [...lists, ...received()];
  const writable = (id: number) => all().some((l) => l.id === id && !l.readOnly);
  const remember = () => (before = tasks.map((x) => ({ ...x })));
  /** It tells every page, as the server does. */
  const saved = (x: TaskDetails): SavedTask => {
    x.etag = String(++version);
    publish("calendar.changed", {});
    return { task: { ...x }, undo: "1" };
  };

  const rule = (r: EventRepeat) => (r.unit ? `FREQ=${{ day: "DAILY", week: "WEEKLY", month: "MONTHLY", year: "YEARLY" }[r.unit]}` : "");
  function fill(x: TaskDetails, { title, notes, due: when, priority, url, repeat, reminder, done }: Partial<TaskFields>) {
    Object.assign(x, title != null && { title }, notes != null && { notes, hasNotes: notes !== "" }, when && due(when), priority != null && { priority }, url != null && { url });
    if (repeat) {
      x.recurrence = rule(repeat);
      x.repeats = x.recurrence !== "";
    }
    if (reminder) {
      x.reminders = reminder.secondsBefore == null ? [] : [{ secondsBefore: reminder.secondsBefore }];
    }
    if (done && x.repeats) {
      Object.assign(x, due({ ...x.when, at: addDays(x.when.at.slice(0, 10), 7) + x.when.at.slice(10) })); // all of them repeat every week
    } else if (done != null) {
      x.done = done;
      x.doneAt = done ? new Date(now).toISOString() : undefined;
    }
  }

  const byDue = (a: Task, b: Task) => (a.due || "9").localeCompare(b.due || "9") || a.id - b.id;

  return {
    tasks,
    /** The answer, or undefined if it is not about tasks. */
    answer(method: string, path: string, query: URLSearchParams, body: unknown): { body: unknown } | undefined {
      const id = Number(/^\/tasks\/(\d+)$/.exec(path)?.[1]);
      const x = tasks.find((t) => t.id === id);
      const give = (body: unknown) => ({ body });
      switch (`${method} ${id ? "/tasks/#" : path}`) {
        case "GET /tasks/lists":
          return give({
            lists: all().map(({ id, accountId, name, color, readOnly, serverReadOnly, hidden, owner }): TaskList => ({
              id, accountId, name, color, readOnly, serverReadOnly, hidden, unreadable: 0, noRepeats: false, open: tasks.filter((t) => t.listId === id && !t.done).length, ...(owner && { owner }),
            })),
            statuses: statuses(),
          } satisfies TaskLists);
        case "POST /tasks/lists": {
          const { accountId, name, color: chosen } = body as NewCalendar;
          lists.push({ id: 71 + lists.length, accountId, name, color: chosen || color, readOnly: false, serverReadOnly: false, hidden: false, unreadable: 0, invitations: false });
          return give(null);
        }
        case "GET /tasks": {
          const done = query.get("done") === "1";
          const list = tasks.filter((t) => t.done === done && all().some((l) => l.id === t.listId)).map(short);
          return give({ tasks: done ? list.sort((a, b) => (b.doneAt ?? "").localeCompare(a.doneAt ?? "")) : list.sort(byDue) } satisfies Tasks);
        }
        case "POST /tasks": {
          const { listId, parentId = 0, ...fields } = body as NewTask;
          if (!writable(listId)) {
            return give(refused(403, { error: text("readOnlyCalendar", "This list can only be read.") }));
          }
          remember();
          const created = task({ list: listId, title: "", parent: parentId }, 499 + version);
          tasks.push(created);
          fill(created, fields);
          return give(saved(created));
        }
        case "POST /tasks/undo": {
          const { undo } = body as RemovedTask;
          tasks.splice(0, tasks.length, ...(undo ? before : tasks));
          publish("calendar.changed", {});
          return give({ task: null, undo: "" });
        }
        case "GET /tasks/#": return give(x);
        case "PUT /tasks/#": {
          const { etag, listId, parentId, ...fields } = body as TaskChange;
          if (x && justBefore?.id === id) {
            Object.assign(x, justBefore.change, { etag: String(++version) });
            justBefore = undefined;
          }
          if (x?.etag !== etag) {
            return give(conflict(x ?? null));
          }
          remember();
          Object.assign(x, parentId != null && { parentId }, listId && { listId, parentId: 0 });
          fill(x, fields);
          return give(saved(x));
        }
        case "DELETE /tasks/#": {
          if (x?.etag !== (body as TaskRemoval).etag) {
            return give(conflict(x ?? null));
          }
          remember();
          tasks.splice(tasks.indexOf(x), 1);
          publish("calendar.changed", {});
          return give({ undo: "1" } satisfies RemovedTask);
        }
        case "POST /search/tasks": {
          const wanted = (body as SearchRequest).query.toLowerCase();
          return give({ tasks: tasks.filter((t) => `${t.title} ${t.notes}`.toLowerCase().includes(wanted)).map(short).sort((a, b) => Number(a.done) - Number(b.done)), more: false, skipped: false } satisfies FoundTasks);
        }
      }
      return undefined;
    },
    /** Another program changes a task. */
    changeElsewhere(id: number, change: Partial<TaskDetails>) {
      Object.assign(tasks.find((t) => t.id === id)!, change, { etag: String(++version) });
      publish("calendar.changed", {});
    },
    /** The same, but only when the next change of the page arrives. */
    changeJustBefore(id: number, change: Partial<TaskDetails>) {
      justBefore = { id, change };
    },
    removeElsewhere(id: number) {
      tasks.splice(tasks.findIndex((t) => t.id === id), 1);
      publish("calendar.changed", {});
    },
  };
}

/** Where the message with a Message-ID is. The made-up ones have their number in it. */
export const refOf = (id: number) => `<${id}@example.org>`;
export const placeOf = (ref: string, messages: MessagePlace[]): MessagePlace | undefined => {
  const m = messages.find((x) => refOf(x.id) === ref);
  return m && { id: m.id, mailboxId: m.mailboxId };
};
