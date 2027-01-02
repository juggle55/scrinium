// Changing tasks: ticking off, deleting and taking back.

import { notify, notifyLater } from "../actions";
import { api, ApiError, type Task, type TaskDetails, type TaskRefusal } from "../api";
import { currentZone } from "../calendar/zone.ts";
import { say, t } from "../i18n";
import { reloadTasks } from "../queries";
import { createStore } from "../store";
import { createKeeper } from "../unsaved";
import { shortDue } from "./format.ts";
import type { Values } from "./form.ts";

/** What a form was opened with, and what the user made of it. */
export type Input = { before: Values; values: Values; task?: TaskDetails };
export const taskKeeper = createKeeper<Input>();

const reason = (err: unknown) => (err instanceof Error ? err.message : "");
export const refusalOf = (err: unknown) => (err instanceof ApiError ? (err.refusal as TaskRefusal | undefined) : undefined);

/** Those that were just ticked off or opened again, until the lists are new. */
const marked = createStore<ReadonlyMap<number, boolean>>(new Map());
export const useMarked = marked.use;

function mark(id: number, done?: boolean) {
  const next = new Map(marked.get());
  if (done === undefined) {
    next.delete(id);
  } else {
    next.set(id, done);
  }
  marked.set(next);
}

/** Marks a task as done or opens it again. A repeating one moves to its next date. */
export async function tick(task: Task, done = !task.done): Promise<void> {
  if (marked.get().has(task.id)) {
    return; // the first click counts
  }
  mark(task.id, done);
  const timeZone = currentZone();
  try {
    const { task: now, undo, warning } = await api.updateTask(task.id, { etag: task.etag, done }, { timeZone });
    const text = !done ? t.tasks.isOpen({ title: task.title }) : now.done ? t.tasks.isDone({ title: task.title }) : t.tasks.nextOn({ date: shortDue(now, timeZone) });
    notify(warning ? `${text} ${say(warning)}` : text, !!warning, undo ? () => void takeBack(undo) : undefined);
  } catch (err) {
    notify(t.tasks.notDone({ reason: reason(err) }), true);
  }
  await reloadTasks().catch(() => {});
  mark(task.id);
}

async function takeBack(undo: string) {
  const tell = notifyLater();
  try {
    await api.undoTask({ undo }, { timeZone: currentZone() });
    await reloadTasks();
    tell(t.tasks.restored);
  } catch (err) {
    void reloadTasks();
    tell(t.form.notRestored({ reason: reason(err) }), true);
  }
}

/** Offers to take a change back. */
export const undoable = (undo: string) => (undo ? () => void takeBack(undo) : undefined);

/** Deletes a task. Returns whether it is gone. */
export async function removeTask(task: Task): Promise<boolean> {
  try {
    const { undo } = await api.deleteTask(task.id, { etag: task.etag }, { timeZone: currentZone() });
    notify(t.tasks.removed, false, undoable(undo));
    return true;
  } catch (err) {
    notify(t.form.notRemoved({ reason: reason(err) }), true);
    return refusalOf(err)?.reason === "deleted";
  } finally {
    void reloadTasks();
  }
}
