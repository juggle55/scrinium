import test from "node:test";
import assert from "node:assert/strict";
import { daysFrom } from "./dates.ts";
import { eventsOn, layoutDay, layoutRow, limitLanes, toEntry, type Entry } from "./layout.ts";
import type { Calendar, CalendarEvent } from "../api";

const calendar = {} as Calendar;
const berlin = "Europe/Berlin";

function entry(title: string, start: string, end: string, zone = berlin): Entry {
  return toEntry({ eventId: 1, key: title, title, start, end, allDay: !start.includes("T") } as CalendarEvent, calendar, zone);
}

const boxes = (entries: Entry[], day: string) =>
  layoutDay(entries, day).map((b) => `${b.entry.event.title} ${b.from}-${b.to} ${b.column + 1}/${b.columns}`);

test("which days an event touches", () => {
  const days = (e: Entry) => [e.firstDay, e.lastDay, e.long];
  assert.deepEqual(days(entry("a", "2026-12-23", "2026-12-24")), ["2026-12-23", "2026-12-23", true]);
  assert.deepEqual(days(entry("a", "2026-12-23", "2026-12-26", "Pacific/Kiritimati")), ["2026-12-23", "2026-12-25", true]);
  assert.deepEqual(days(entry("a", "2026-12-23", "2026-12-23")), ["2026-12-23", "2026-12-23", true]);
  assert.deepEqual(days(entry("a", "2026-12-23T21:00:00Z", "2026-12-24T01:00:00Z")), ["2026-12-23", "2026-12-24", false]);
  assert.deepEqual(days(entry("a", "2026-12-23T21:00:00Z", "2026-12-23T23:00:00Z")), ["2026-12-23", "2026-12-23", false]);
  assert.deepEqual(days(entry("a", "2026-12-23T23:00:00Z", "2026-12-23T23:00:00Z")), ["2026-12-24", "2026-12-24", false]);
  assert.deepEqual(days(entry("a", "2026-12-23T08:00:00Z", "2026-12-25T08:00:00Z")), ["2026-12-23", "2026-12-25", true]);
  assert.deepEqual(days(entry("a", "2026-12-23T08:00:00Z", "2026-12-23T12:00:00Z", "Pacific/Kiritimati")), ["2026-12-23", "2026-12-24", false]);
});

test("across midnight", () => {
  const party = [entry("party", "2026-12-31T21:00:00Z", "2027-01-01T02:00:00Z")];
  assert.deepEqual(boxes(party, "2026-12-31"), ["party 1320-1440 1/1"]);
  assert.deepEqual(boxes(party, "2027-01-01"), ["party 0-180 1/1"]);
  assert.deepEqual(boxes(party, "2027-01-02"), []);
  assert.deepEqual(boxes([entry("late", "2026-12-23T22:55:00Z", "2026-12-23T23:00:00Z")], "2026-12-23"), ["late 1415-1440 1/1"]);
  assert.deepEqual(boxes([entry("late", "2026-12-23T20:00:00Z", "2026-12-23T23:00:00Z")], "2026-12-23"), ["late 1260-1440 1/1"]);
});

test("when the clocks change", () => {
  // 1:30 to 3:30 takes one hour in March and three in October.
  assert.deepEqual(boxes([entry("a", "2026-03-29T00:30:00Z", "2026-03-29T01:30:00Z")], "2026-03-29"), ["a 90-210 1/1"]);
  assert.deepEqual(boxes([entry("a", "2026-10-24T23:30:00Z", "2026-10-25T02:30:00Z")], "2026-10-25"), ["a 90-210 1/1"]);
  // From the first 2:45 to the second 2:15.
  assert.deepEqual(boxes([entry("a", "2026-10-25T00:45:00Z", "2026-10-25T01:15:00Z")], "2026-10-25"), ["a 165-195 1/1"]);
});

test("overlapping events share the width", () => {
  const at = (title: string, from: string, to: string) => entry(title, `2026-12-23T${from}:00Z`, `2026-12-23T${to}:00Z`, "UTC");
  assert.deepEqual(
    boxes([at("c", "09:30", "11:00"), at("a", "08:00", "10:00"), at("b", "09:00", "09:30"), at("d", "11:00", "12:00")], "2026-12-23"),
    ["a 480-600 1/2", "b 540-570 2/2", "c 570-660 2/2", "d 660-720 1/1"],
  );
  // Short ones are drawn longer than they are and must not cover each other.
  assert.deepEqual(boxes([at("a", "08:00", "08:05"), at("b", "08:10", "08:15")], "2026-12-23"), ["a 480-505 1/2", "b 490-515 2/2"]);
  // No two boxes in the same column touch, whatever comes.
  let seed = 1;
  const random = (n: number) => (seed = (seed * 48271) % 2147483647) % n;
  const many = Array.from({ length: 300 }, (_, i) => {
    const from = Date.UTC(2026, 11, 23) + random(1400) * 60_000;
    return entry(String(i), new Date(from).toISOString(), new Date(from + random(200) * 60_000).toISOString(), "UTC");
  });
  const all = layoutDay(many, "2026-12-23");
  assert.equal(all.length, 300);
  for (const a of all) {
    assert.ok(a.column < a.columns && a.from < a.to && a.to <= 1440);
    for (const b of all) {
      assert.ok(a === b || a.to <= b.from || b.to <= a.from || (a.column !== b.column && a.columns === b.columns));
    }
  }
});

test("rows of days", () => {
  const week = daysFrom("2026-12-21", 7);
  const list = [
    entry("short", "2026-12-23T08:00:00Z", "2026-12-23T09:00:00Z"),
    entry("early", "2026-12-23T07:00:00Z", "2026-12-23T08:00:00Z"),
    entry("trip", "2026-12-22", "2026-12-25"),
    entry("over", "2026-12-19", "2026-12-30"),
    entry("gone", "2026-12-19", "2026-12-21"),
    entry("sunday", "2026-12-27T20:00:00Z", "2026-12-28T02:00:00Z"),
  ];
  const row = layoutRow(list, week);
  assert.deepEqual(
    row.map((b) => `${b.entry.event.title} ${b.first}-${b.last} lane ${b.lane}${b.before ? " <" : ""}${b.after ? " >" : ""}`),
    ["over 0-6 lane 0 < >", "trip 1-3 lane 1", "early 2-2 lane 2", "short 2-2 lane 3", "sunday 6-6 lane 1"],
  );
  const limited = limitLanes(row, 3, 7);
  assert.deepEqual(limited.visible.map((b) => b.entry.event.title), ["over", "trip", "sunday"]);
  assert.deepEqual(limited.more, [0, 0, 2, 0, 0, 0, 0]);
  assert.deepEqual(limitLanes(row, 4, 7).more, [0, 0, 0, 0, 0, 0, 0]);
  assert.deepEqual(limitLanes(row, 1, 7), { visible: [], more: [1, 2, 4, 2, 1, 1, 2] });
});

test("the list", () => {
  const list = [
    entry("night", "2026-12-22T22:00:00Z", "2026-12-23T01:00:00Z"),
    entry("trip", "2026-12-22", "2026-12-25"),
    entry("lunch", "2026-12-23T11:00:00Z", "2026-12-23T12:00:00Z"),
  ];
  const on = (day: string, first: string) => eventsOn(list, day, first).map((e) => e.event.title);
  assert.deepEqual(on("2026-12-22", "2026-12-22"), ["trip", "night"]);
  assert.deepEqual(on("2026-12-23", "2026-12-22"), ["trip", "lunch"]);
  assert.deepEqual(on("2026-12-23", "2026-12-23"), ["trip", "night", "lunch"]);
  assert.deepEqual(on("2026-12-25", "2026-12-23"), []);
});
