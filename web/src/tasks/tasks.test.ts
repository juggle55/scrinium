import test from "node:test";
import assert from "node:assert/strict";
import type { Task, TaskList } from "../apiTypes.ts";
import { asTree, groupsOf, isOverdue, ofShownLists, readTasks, taskPath, viewPath, waitingToday } from "./tasks.ts";

const zone = "Europe/Berlin";
const now = Date.parse("2026-12-24T09:00:00+01:00");
const task = (id: number, due = "", more: Partial<Task> = {}): Task => ({
  id, listId: 1, parentId: 0, etag: "1", title: `T${id}`, due, allDay: due.length === 10, priority: "", repeats: false, done: false, hasNotes: false, ...more,
});
const say = (list: ReturnType<typeof groupsOf>) => list.map((g) => `${g.day ?? g.kind}: ${g.rows.map((r) => (r.below ? "-" : "") + r.task.id).join(" ")}`).join(" | ");

test("addresses lead to a view and a task, and unknown ones to today", () => {
  for (const [address, want] of Object.entries({
    "/tasks": { view: "today" }, "/tasks/": { view: "today" }, "/tasks/soon": { view: "soon" }, "/tasks/list/5": { view: 5 }, "/tasks/list/5/t/7": { view: 5, task: 7 },
    "/tasks/today/t/12": { view: "today", task: 12 }, "/tasks/list": { view: "today" }, "/tasks/other/t/3": { view: "today", task: 3 }, "/tasks/x/y": { view: "today" },
  })) {
    assert.deepEqual(readTasks(address), want, address);
  }
  assert.deepEqual([viewPath("all"), viewPath(3), taskPath(3, 4), taskPath("today", 4)], ["/tasks/all", "/tasks/list/3", "/tasks/list/3/t/4", "/tasks/today/t/4"]);
});

test("each view has its days", () => {
  const list = [task(1, "2026-12-20"), task(2, "2026-12-24T07:00:00Z"), task(3, "2026-12-24"), task(4, "2026-12-24T23:30:00Z"), task(5, "2026-12-25"), task(6, "2026-12-31"), task(7, "2027-01-20"), task(8)];
  assert.equal(say(groupsOf("today", list, now, zone)), "overdue: 1 | today: 2 3");
  // Half past midnight on the 25th, in Berlin.
  assert.equal(say(groupsOf("soon", list, now, zone)), "2026-12-25: 4 5 | 2026-12-31: 6");
  assert.equal(say(groupsOf("all", list, now, zone)), "overdue: 1 | today: 2 3 | 2026-12-25: 4 5 | later: 6 7 | noDate: 8");
  assert.equal(waitingToday(list, now, zone), 3);
  assert.deepEqual(list.map((x) => isOverdue(x, now, zone)), [true, true, false, false, false, false, false, false]);
  assert.equal(isOverdue(task(1, "2026-12-20", { done: true }), now, zone), false);
});

test("what belongs to a task is below it, whatever others have written", () => {
  const show = (list: Task[]) => asTree(list).map((r) => (r.below ? "-" : "") + r.task.id).join(" ");
  assert.equal(show([task(1), task(2, "", { parentId: 4 }), task(3, "", { parentId: 2 }), task(4), task(5, "", { parentId: 99 })]), "1 4 -2 -3 5");
  assert.equal(show([task(1, "", { parentId: 2 }), task(2, "", { parentId: 1 }), task(3, "", { parentId: 3 })]), "3 1 -2");
  assert.equal(say(groupsOf(2, [task(1), task(2, "", { listId: 2 }), task(3, "", { listId: 2, parentId: 1 })], now, zone)), "all: 2 3");
});

test("hidden lists are left out", () => {
  const list = (id: number, hidden: boolean): TaskList => ({ id, name: "", color: "", open: 0, readOnly: false, serverReadOnly: false, hidden, unreadable: 0, withEvents: false, noRepeats: false });
  assert.deepEqual(ofShownLists([task(1), task(2, "", { listId: 2 }), task(3, "", { listId: 3 })], [list(1, false), list(2, true)]).map((x) => x.id), [1]);
});
