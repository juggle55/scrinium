import test from "node:test";
import assert from "node:assert/strict";
import type { Calendar, CalendarEvent } from "../api";
import { toEntry, type Entry } from "./layout.ts";
import { eventsToday } from "./today.ts";

const berlin = "Europe/Berlin";

function entry(title: string, start: string, end: string, more: Partial<CalendarEvent> = {}, zone = berlin): Entry {
  return toEntry({ eventId: 1, key: title, title, start, end, allDay: !start.includes("T"), ...more } as CalendarEvent, {} as Calendar, zone);
}

const show = (entries: Entry[], now: string, zone = berlin) => {
  const { day, events, left, next } = eventsToday(entries, Date.parse(now), zone);
  return { day, events: events.map(({ entry, over }) => entry.event.title + (over ? " over" : "")).join(", "), left, next: next?.event.title };
};

test("over, running and coming, whole days first", () => {
  const list = [
    entry("dinner", "2026-12-24T17:00:00Z", "2026-12-24T19:00:00Z"),
    entry("coffee", "2026-12-24T07:00:00Z", "2026-12-24T08:00:00Z"),
    entry("walk", "2026-12-24T07:30:00Z", "2026-12-24T09:30:00Z"),
    entry("holiday", "2026-12-24", "2026-12-25"),
    entry("yesterday", "2026-12-23", "2026-12-24"),
    entry("tomorrow", "2026-12-25T08:00:00Z", "2026-12-25T09:00:00Z"),
  ];
  assert.deepEqual(show(list, "2026-12-24T08:00:00Z"), { day: "2026-12-24", events: "holiday, coffee over, walk, dinner", left: true, next: undefined });
  assert.equal(show(list, "2026-12-24T07:59:59Z").events, "holiday, coffee, walk, dinner");
});

test("nothing left: the first event of tomorrow", () => {
  const list = [
    entry("coffee", "2026-12-24T07:00:00Z", "2026-12-24T08:00:00Z"),
    entry("late", "2026-12-25T12:00:00Z", "2026-12-25T13:00:00Z"),
    entry("early", "2026-12-25T07:00:00Z", "2026-12-25T08:00:00Z"),
  ];
  assert.deepEqual(show(list, "2026-12-24T09:00:00Z"), { day: "2026-12-24", events: "coffee over", left: false, next: "early" });
  const holiday = entry("holiday", "2026-12-25", "2026-12-27");
  assert.equal(show([...list, holiday], "2026-12-24T09:00:00Z").next, "holiday");
  assert.deepEqual(show(list.slice(0, 1), "2026-12-24T09:00:00Z"), { day: "2026-12-24", events: "coffee over", left: false, next: undefined });
  assert.deepEqual(show([], "2026-12-24T09:00:00Z"), { day: "2026-12-24", events: "", left: false, next: undefined });
  // The day after tomorrow is too far away.
  assert.equal(show([entry("later", "2026-12-26T07:00:00Z", "2026-12-26T08:00:00Z")], "2026-12-24T09:00:00Z").next, undefined);
});

test("a whole day lasts until midnight", () => {
  const list = [entry("holiday", "2026-12-24", "2026-12-25")];
  assert.deepEqual(show(list, "2026-12-24T22:59:59Z"), { day: "2026-12-24", events: "holiday", left: true, next: undefined });
  assert.deepEqual(show(list, "2026-12-24T23:00:00Z"), { day: "2026-12-25", events: "", left: false, next: undefined });
});

test("over midnight, and at midnight", () => {
  const list = [entry("party", "2026-12-24T21:00:00Z", "2026-12-25T01:00:00Z"), entry("lunch", "2026-12-25T11:00:00Z", "2026-12-25T12:00:00Z")];
  assert.deepEqual(show(list, "2026-12-24T22:59:59Z"), { day: "2026-12-24", events: "party", left: true, next: undefined });
  assert.deepEqual(show(list, "2026-12-24T23:00:00Z"), { day: "2026-12-25", events: "party, lunch", left: true, next: undefined });
  assert.equal(show(list, "2026-12-25T01:00:00Z").events, "party over, lunch");
});

test("in another time zone", () => {
  const list = (zone: string) => [
    entry("call", "2026-12-24T16:00:00Z", "2026-12-24T17:00:00Z", {}, zone),
    entry("holiday", "2026-12-25", "2026-12-26", {}, zone),
  ];
  assert.deepEqual(show(list(berlin), "2026-12-24T15:00:00Z"), { day: "2026-12-24", events: "call", left: true, next: undefined });
  // In Tokyo it is after midnight already.
  assert.deepEqual(show(list("Asia/Tokyo"), "2026-12-24T15:00:00Z", "Asia/Tokyo"), { day: "2026-12-25", events: "holiday, call", left: true, next: undefined });
  assert.deepEqual(show(list("America/New_York"), "2026-12-24T18:00:00Z", "America/New_York"), { day: "2026-12-24", events: "call over", left: false, next: "holiday" });
});

test("nobody waits for what was cancelled or declined", () => {
  const list = [
    entry("off", "2026-12-24T17:00:00Z", "2026-12-24T19:00:00Z", { cancelled: true }),
    entry("no", "2026-12-24T18:00:00Z", "2026-12-24T19:00:00Z", { declined: true }),
    entry("off tomorrow", "2026-12-25T07:00:00Z", "2026-12-25T08:00:00Z", { cancelled: true }),
    entry("tomorrow", "2026-12-25T08:00:00Z", "2026-12-25T09:00:00Z"),
  ];
  assert.deepEqual(show(list, "2026-12-24T09:00:00Z"), { day: "2026-12-24", events: "off, no", left: false, next: "tomorrow" });
});
