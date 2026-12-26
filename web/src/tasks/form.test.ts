import test from "node:test";
import assert from "node:assert/strict";
import type { TaskDetails } from "../apiTypes.ts";
import { changes, isDirty, newValues, toNewTask, toValues, type Values } from "./form.ts";

const zone = "Europe/Berlin";
const today = "2026-12-24";
const details = (more: Partial<TaskDetails> = {}): TaskDetails => ({
  id: 1, listId: 1, parentId: 0, etag: "1", title: "Bins", due: "2026-12-28", allDay: true, priority: "", repeats: false, done: false, hasNotes: false,
  notes: "", url: "", when: { at: "2026-12-28", allDay: true, timeZone: "" }, recurrence: "", reminders: [], ...more,
});

test("what was not touched is not sent", () => {
  for (const x of [
    details(),
    details({ when: { at: "", allDay: false, timeZone: "" } }),
    details({ when: { at: "2026-12-28T18:00", allDay: false, timeZone: "America/New_York" }, reminders: [{ secondsBefore: 900 }], priority: "high" }),
    details({ recurrence: "FREQ=WEEKLY;BYDAY=MO" }),
    details({ recurrence: "FREQ=MONTHLY;BYDAY=2TU;BYSETPOS=1" }),
    details({ reminders: [{ secondsBefore: 0 }, { secondsBefore: 900 }] }),
  ]) {
    const v = toValues(x, today, zone);
    assert.deepEqual(changes(v, { ...v }), {});
    assert.equal(isDirty(v, { ...v, title: " Bins " }), false);
  }
});

test("only what differs is sent", () => {
  const change = (x: TaskDetails, patch: Partial<Values>) => {
    const v = toValues(x, today, zone);
    return changes(v, { ...v, ...patch });
  };
  const weekly = details({ recurrence: "FREQ=WEEKLY;BYDAY=MO" });
  assert.deepEqual(change(details(), { title: "Paper", priority: "low" }), { title: "Paper", priority: "low" });
  assert.deepEqual(change(details(), { allDay: false, time: "18:00" }), { due: { at: "2026-12-28T18:00", allDay: false, timeZone: zone } });
  // Put off by a day, it is on Mondays all the same.
  assert.deepEqual(change(weekly, { startDay: "2026-12-29" }), { due: { at: "2026-12-29", allDay: true, timeZone: "" } });
  assert.deepEqual(Object.keys(change(details({ recurrence: "FREQ=MONTHLY" }), { startDay: "2026-12-29" })), ["due", "repeat"]);
  assert.deepEqual(change(weekly, { weekdays: [0, 3] }).repeat?.weekdays, [0, 3]);
  // Without a date, there is nothing that repeats or reminds.
  const none = change(details({ recurrence: "FREQ=WEEKLY", reminders: [{ secondsBefore: 900 }] }), { hasDue: false });
  assert.deepEqual([none.due?.at, none.repeat?.unit, none.reminder], ["", "", { secondsBefore: null }]);
  // In another list, it belongs to no other task.
  assert.deepEqual(change(details({ parentId: 7 }), { listId: 2, parentId: 0 }), { listId: 2 });
});

test("a new task has only what was filled in", () => {
  assert.deepEqual(toNewTask({ ...newValues(3, today, zone), title: "Milk" }), { listId: 3, title: "Milk" });
  assert.deepEqual(toNewTask({ ...newValues(3, today, zone, { title: "Milk", hasDue: true }), unit: "day" }), {
    listId: 3, title: "Milk", due: { at: today, allDay: true, timeZone: "" }, repeat: { unit: "day", interval: 1, weekdays: [3], monthly: "date", count: 0, until: "" },
  });
});
