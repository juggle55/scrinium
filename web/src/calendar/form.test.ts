import test from "node:test";
import assert from "node:assert/strict";
import type { CalendarEventDetails } from "../api";
import { changes, concernsOthers, isDirty, monthlyChoices, moveStart, newValues, toNewEvent, toRepeat, toRule, toValues } from "./form.ts";

const zone = "Europe/Berlin";

const event = (patch: Partial<CalendarEventDetails>): CalendarEventDetails => ({
  eventId: 1, calendarId: 2, key: "", start: "", end: "", allDay: false, title: "Lunch", location: "", repeats: false, cancelled: false, declined: false, mine: null, senderId: 0, canFollow: false, unsent: 0,
  incomplete: false, description: "", url: "", timeZone: zone, recurrence: "", organizer: null, attendees: [], reminders: [], etag: '"1"',
  times: { allDay: false, start: "2026-03-27T12:00", end: "2026-03-27T13:00", timeZone: zone }, ...patch,
});

test("new events", () => {
  const v = newValues("2026-12-31", 23.5 * 60, zone, 3);
  assert.deepEqual(toNewEvent({ ...v, title: "x" }), {
    calendarId: 3, title: "x", location: "", description: "",
    times: { allDay: false, start: "2026-12-31T23:30", end: "2027-01-01T00:30", timeZone: zone },
    repeat: { unit: "", interval: 1, weekdays: [3], monthly: "date", count: 0, until: "" },
    reminder: { secondsBefore: null }, attendees: [], senderId: 0, notify: "",
  });
  // The next full hour can be tomorrow.
  assert.equal(newValues("2026-12-31", 24 * 60, zone, 3).startDay, "2027-01-01");
});

test("only what changed is sent", () => {
  const before = toValues(event({ repeats: true, recurrence: "FREQ=WEEKLY;BYDAY=FR;WKST=SU", reminders: [{ secondsBefore: 900 }] }), zone);
  assert.equal(isDirty(before, before), false);
  assert.deepEqual(changes(before, { ...before, title: "Dinner" }), { title: "Dinner" });
  assert.deepEqual(changes(before, { ...before, reminder: "none" }), { reminder: { secondsBefore: null } });
  assert.deepEqual(changes(before, { ...before, reminder: 0 }), { reminder: { secondsBefore: 0 } });
  assert.deepEqual(changes(before, { ...before, calendarId: 9 }), { calendarId: 9 });
  // Fields that are not visible do not count.
  assert.equal(isDirty(before, { ...before, monthly: "weekday", until: "2030-01-01", count: 3 }), false);
  assert.deepEqual(changes(before, { ...before, endTime: "14:00" }), {
    times: { allDay: false, start: "2026-03-27T12:00", end: "2026-03-27T14:00", timeZone: zone },
  });
  // On another day, the rule has to follow.
  const moved = changes(before, moveStart(before, "2026-03-28", "12:00"));
  assert.deepEqual(moved.repeat?.weekdays, [5]);
  assert.equal(moved.times?.end, "2026-03-28T13:00");
  const ended = changes(before, { ...before, unit: "" });
  assert.equal(ended.repeat?.unit, "");
});

test("what the form cannot show stays", () => {
  const before = toValues(
    event({ repeats: true, recurrence: "FREQ=MONTHLY;BYDAY=MO,TU;BYSETPOS=1", reminders: [{ secondsBefore: 1 }, { secondsBefore: 2 }] }),
    zone,
  );
  assert.equal(before.unit, "keep");
  assert.equal(before.reminder, "keep");
  assert.deepEqual(changes(before, moveStart(before, before.startDay, "15:00")), {
    times: { allDay: false, start: "2026-03-27T15:00", end: "2026-03-27T16:00", timeZone: zone },
  });
  // Extra dates without a rule
  assert.equal(toValues(event({ repeats: true }), zone).unit, "keep");
});

test("whole days", () => {
  const before = toValues(event({ allDay: true, times: { allDay: true, start: "2026-03-27", end: "2026-03-29", timeZone: "" } }), zone);
  assert.equal(before.endDay, "2026-03-28");
  assert.equal(isDirty(before, before), false);
  const moved = moveStart(before, "2026-04-01", before.startTime);
  assert.deepEqual(changes(before, moved).times, { allDay: true, start: "2026-04-01", end: "2026-04-03", timeZone: "" });
  assert.equal(changes(before, { ...before, allDay: false }).times?.timeZone, zone);
});

test("rules in the form", () => {
  const friday = "2026-03-27"; // the fourth and last one
  for (const [rule, want] of [
    ["FREQ=DAILY;INTERVAL=3;COUNT=5", { unit: "day", interval: 3, ends: "count", count: 5 }],
    ["FREQ=DAILY;BYDAY=MO,TU,WE,TH,FR", { unit: "week", interval: 1, weekdays: [0, 1, 2, 3, 4] }],
    ["FREQ=WEEKLY", { unit: "week", interval: 1, weekdays: [4] }],
    ["FREQ=WEEKLY;BYDAY=FR,MO;UNTIL=20260501T220000Z", { unit: "week", interval: 1, weekdays: [0, 4], ends: "until", until: "2026-05-02" }],
    ["FREQ=MONTHLY", { unit: "month", interval: 1, monthly: "date" }],
    ["FREQ=MONTHLY;BYMONTHDAY=27", { unit: "month", interval: 1, monthly: "date" }],
    ["FREQ=MONTHLY;BYDAY=4FR", { unit: "month", interval: 1, monthly: "weekday" }],
    ["FREQ=MONTHLY;BYDAY=-1FR", { unit: "month", interval: 1, monthly: "lastWeekday" }],
    ["FREQ=YEARLY;BYMONTH=3;BYMONTHDAY=27", { unit: "year", interval: 1 }],
    ...[
      "FREQ=MONTHLY;BYDAY=3FR", "FREQ=MONTHLY;BYDAY=4MO", "FREQ=MONTHLY;BYMONTHDAY=1,27", "FREQ=MONTHLY;BYMONTHDAY=-1", "FREQ=YEARLY;BYMONTH=3,4",
      "FREQ=YEARLY;BYMONTH=3;BYDAY=-1FR", "FREQ=HOURLY", "FREQ=DAILY;INTERVAL=2;BYDAY=MO", "FREQ=WEEKLY;BYMONTH=3", "FREQ=DAILY;COUNT=1000", "x",
    ].map((r) => [r, { unit: "keep" }] as const),
  ] as const) {
    assert.deepEqual(toRepeat(rule, friday, zone), want, rule);
  }
  assert.deepEqual(monthlyChoices(friday), ["date", "weekday", "lastWeekday"]);
  assert.deepEqual(monthlyChoices("2026-03-30"), ["date", "lastWeekday"]);
  assert.deepEqual(monthlyChoices("2026-03-02"), ["date", "weekday"]);
  const v = { ...newValues(friday, 0, zone, 1), unit: "month" as const, monthly: "lastWeekday" as const };
  assert.deepEqual(toRule(v, String), { unit: "month", interval: 1, weekdays: [{ day: 4, position: -1 }] });
});

test("moving the start", () => {
  const v = newValues("2026-03-27", 23 * 60, zone, 1);
  const later = moveStart(v, "2026-03-31", "23:45");
  assert.deepEqual([later.endDay, later.endTime], ["2026-04-01", "00:45"]);
  assert.equal(moveStart(v, "", "23:45"), v);
  assert.equal(moveStart({ ...v, monthly: "lastWeekday" }, "2026-03-02", "10:00").monthly, "date");
});

test("participants", () => {
  const person = (addr: string, optional = false) => ({ name: "", addr, status: "accepted", optional, comment: "", told: "current" as const });
  const before = toValues(event({ organizer: person("me@x.test"), attendees: [person("ME@x.test"), person("bob@x.test", true)], senderId: 3 }), zone);
  assert.deepEqual(before.people, [{ name: "", addr: "bob@x.test", optional: true }]);
  assert.equal(isDirty(before, { ...before, senderId: 4, people: [...before.people] }), true);
  assert.deepEqual(changes(before, { ...before, people: [] }), { attendees: [], senderId: 3 });
  assert.equal(concernsOthers(before, { ...before, title: "x" }), true);
  assert.equal(concernsOthers(before, { ...before, reminder: 60, calendarId: 9 }), false);
  const alone = toValues(event({}), zone);
  assert.equal(isDirty(alone, { ...alone, senderId: 4 }), false);
  assert.equal(concernsOthers(alone, { ...alone, title: "x" }), false);
  assert.equal(concernsOthers(alone, { ...alone, people: before.people }), true);
});
