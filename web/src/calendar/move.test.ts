import test from "node:test";
import assert from "node:assert/strict";
import { daysFrom, momentOf, later } from "./dates.ts";
import { changes, draftValues, newValues, toRepeat, type Values } from "./form.ts";
import { layoutRow, limitLanes, toEntry } from "./layout.ts";
import { canMove, draftOf, drawnEntry, moved, pullOf, pullValues, type Pull, type Spot } from "./move.ts";
import type { Calendar, CalendarEvent } from "../api";

const berlin = "Europe/Berlin";
const entry = (start: string, end: string, zone = berlin, more: Partial<CalendarEvent> = {}, calendar: Partial<Calendar> = {}) =>
  toEntry({ eventId: 1, key: "", title: "a", start, end, allDay: !start.includes("T"), ...more } as CalendarEvent, calendar as Calendar, zone);
const at = (day: number, minutes = 0): Spot => ({ day, minutes });
const by = (days: number, minutes = 0): Pull => ({ edge: "move", days, minutes });

test("a clock and the moments it shows", () => {
  const iso = (day: string, minutes: number, zone = berlin) => new Date(momentOf({ day, minutes }, zone)).toISOString();
  assert.equal(iso("2026-12-24", 570), "2026-12-24T08:30:00.000Z");
  assert.equal(iso("2026-03-29", 150), "2026-03-29T01:30:00.000Z"); // 2:30 does not exist, it is 3:30
  assert.equal(iso("2026-10-25", 150), "2026-10-25T00:30:00.000Z"); // the first of two
  assert.equal(iso("2026-03-29", 240), "2026-03-29T02:00:00.000Z");
  assert.deepEqual(later({ day: "2026-12-31", minutes: 1430 }, 15), { day: "2027-01-01", minutes: 5 });
  assert.deepEqual(later({ day: "2027-01-01", minutes: 5 }, -15), { day: "2026-12-31", minutes: 1430 });
});

test("pulling goes in steps and stays on the day under the pointer", () => {
  const e = entry("2026-12-24T08:10:00Z", "2026-12-24T09:10:00Z"); // 9:10
  const pull = (from: Spot, to: Spot) => {
    const { days, minutes } = pullOf(e, "move", from, to);
    return [days, minutes];
  };
  assert.deepEqual(pull(at(3, 560), at(3, 566)), [0, 0]);
  assert.deepEqual(pull(at(3, 560), at(3, 568)), [0, 15]);
  assert.deepEqual(pull(at(3, 560), at(1, 500)), [-2, -60]);
  assert.deepEqual(pull(at(3, 560), at(3, -300)), [0, -550]); // midnight
  assert.deepEqual(pull(at(3, 560), at(3, 3000)), [0, 875]); // 23:45
});

test("bars go by days only", () => {
  const long = entry("2026-12-24T08:00:00Z", "2026-12-26T08:00:00Z");
  assert.deepEqual(pullOf(long, "move", at(3, 20), at(4, 900)), by(1));
  assert.deepEqual(pullOf(entry("2026-12-24", "2026-12-25"), "move", at(3, 20), at(2, 900)), by(-1));
  const whole = moved(entry("2026-12-24", "2026-12-26"), by(7), berlin);
  assert.deepEqual([whole.event.start, whole.event.end, whole.event.allDay, whole.pending], ["2026-12-31", "2027-01-02", true, true]);
});

test("the lower edge", () => {
  const e = entry("2026-12-24T21:00:00Z", "2026-12-24T22:00:00Z"); // 22:00 to 23:00
  const end = (to: Spot, x = e) => {
    const pull = pullOf(x, "end", at(3, 1380), to);
    const m = moved(x, pull, berlin);
    return [pull.minutes, m.start.minutes, m.end.day, m.end.minutes, m.long];
  };
  assert.deepEqual(end(at(3, 1410)), [30, 1320, "2026-12-24", 1410, false]);
  assert.deepEqual(end(at(3, 0)), [-45, 1320, "2026-12-24", 1335, false]);
  assert.deepEqual(end(at(3, 1440)), [60, 1320, "2026-12-25", 0, false]);
  assert.deepEqual(end(at(4, 60)), [120, 1320, "2026-12-25", 60, false]);
  assert.deepEqual(end(at(6, 60)).slice(2), ["2026-12-25", 1305, false]); // less than a day
  const none = entry("2026-12-24T21:00:00Z", "2026-12-24T21:00:00Z");
  assert.deepEqual(end(at(3, 0), none).slice(0, 2), [0, 1320]); // it gets no shorter than nothing
});

test("across the change of the clocks, the time on the wall counts", () => {
  const e = entry("2026-03-28T08:00:00Z", "2026-03-28T09:00:00Z"); // 9:00
  const sunday = moved(e, by(1), berlin);
  assert.deepEqual([sunday.event.start, sunday.event.end], ["2026-03-29T07:00:00.000Z", "2026-03-29T08:00:00.000Z"]);
  const autumn = moved(entry("2026-10-24T07:00:00Z", "2026-10-24T08:00:00Z"), by(1), berlin);
  assert.equal(autumn.event.start, "2026-10-25T08:00:00.000Z");
  // 2:30 does not exist, and an event never ends before it begins.
  const night = moved(entry("2026-03-28T01:30:00Z", "2026-03-28T02:00:00Z"), by(1), berlin);
  assert.ok(night.event.end >= night.event.start);
});

const values = (zone: string, change: Partial<Values> = {}): Values => ({ ...newValues("2026-12-24", 540, zone, 1), ...change });

test("the time zone of the event stays", () => {
  const v = values("America/New_York");
  assert.deepEqual(changes(v, pullValues(v, by(0, 60))), { times: { allDay: false, start: "2026-12-24T10:00", end: "2026-12-24T11:00", timeZone: "America/New_York" } });
  assert.deepEqual(changes(v, pullValues(v, by(1, -600))).times?.start, "2026-12-24T23:00");
  assert.deepEqual(changes(v, pullValues(v, by(0, -600))).times, { allDay: false, start: "2026-12-23T23:00", end: "2026-12-24T00:00", timeZone: "America/New_York" });
  assert.deepEqual(changes(v, pullValues(v, { edge: "end", days: 0, minutes: 45 })).times?.end, "2026-12-24T10:45");
  assert.deepEqual(changes(v, pullValues(v, { edge: "end", days: 0, minutes: -300 })).times?.end, "2026-12-24T09:15");
  assert.deepEqual(changes(v, pullValues(v, by(0))), {});
  const whole = values(berlin, { allDay: true, endDay: "2026-12-26" });
  assert.deepEqual(changes(whole, pullValues(whole, by(2))).times, { allDay: true, start: "2026-12-26", end: "2026-12-29", timeZone: "" });
});

test("all days of a series go along, and come back", () => {
  const v = values(berlin, { unit: "week", weekdays: [0, 3, 6] });
  const now = pullValues(v, by(1));
  assert.deepEqual([...now.weekdays].sort(), [0, 1, 4]);
  assert.deepEqual([...changes(now, v).repeat!.weekdays].sort(), [0, 3, 6]);
  assert.equal(changes(now, v).times?.start, "2026-12-24T09:00");
  assert.equal(changes(v, pullValues(v, by(0, 30))).repeat, undefined);
  // The last Thursday of the month becomes the last Friday.
  const last = values(berlin, { startDay: "2026-12-31", endDay: "2026-12-31", ...toRepeat("FREQ=MONTHLY;BYDAY=-1TH", "2026-12-31", berlin) });
  assert.equal(last.monthly, "lastWeekday");
  assert.equal(pullValues(last, by(-1)).monthly, "lastWeekday");
});

test("not everything moves", () => {
  const e = (more: Partial<CalendarEvent>, calendar: Partial<Calendar> = {}) => canMove(entry("2026-12-24", "2026-12-25", berlin, more, calendar));
  assert.deepEqual([e({}), e({ busy: true }), e({ fixed: true }), e({}, { readOnly: true })], [true, false, false, false]);
});

test("what is moved stays in view on a full day", () => {
  const list = ["b", "c", "d", "e"].map((title) => entry("2026-12-24", "2026-12-25", berlin, { title }));
  list.push(moved(entry("2026-12-22T08:00:00Z", "2026-12-22T09:00:00Z"), by(2), berlin));
  const { visible } = limitLanes(layoutRow(list, ["2026-12-24"]), 2, 1);
  assert.deepEqual(visible.map((b) => b.entry.pending), [true]);
});

/** What pulling over free time makes, in a week from a day on. */
const drawn = (from: Spot, to?: Spot, { first = "2026-12-21", allDay = false } = {}) => {
  const { start, end } = draftOf(daysFrom(first, 7), from, to, allDay, berlin);
  const clock = ({ day, minutes }: { day: string; minutes: number }) => `${day.slice(5)} ${Math.floor(minutes / 60)}:${String(minutes % 60).padStart(2, "0")}`;
  return `${clock(start)}, ${clock(end)}`;
};

test("a new event has all steps that were touched, up or down", () => {
  assert.equal(drawn(at(3, 547), at(3, 640)), "12-24 9:00, 12-24 10:45");
  assert.equal(drawn(at(3, 640), at(3, 547)), "12-24 9:00, 12-24 10:45");
  assert.equal(drawn(at(3, 547), at(3, 552)), "12-24 9:00, 12-24 9:15");
  assert.equal(drawn(at(3, 547)), "12-24 9:00, 12-24 10:00"); // a finger that only stays there: the same as a click
  assert.equal(drawn(at(3, 578)), "12-24 9:30, 12-24 10:30");
});

test("a new event reaches the end of the day, over midnight, and over days", () => {
  assert.equal(drawn(at(3, 1300), at(3, 2000)), "12-24 21:30, 12-25 0:00");
  assert.equal(drawn(at(3, 100), at(3, -50)), "12-24 0:00, 12-24 1:45");
  assert.equal(drawn(at(3, 1380), at(4, 50)), "12-24 23:00, 12-25 1:00");
  assert.equal(drawn(at(4, 50), at(3, 1380)), "12-24 23:00, 12-25 1:00");
  assert.equal(drawn(at(3, 1430)), "12-24 23:30, 12-25 0:30");
  const calendar = { id: 3, color: "#123" } as Calendar;
  const long = drawnEntry(draftOf(daysFrom("2026-12-21", 7), at(1, 600), at(3, 600), false, berlin), calendar, berlin);
  assert.deepEqual([long.long, long.drawn, long.firstDay, long.lastDay], [true, true, "2026-12-22", "2026-12-24"]);
  assert.equal(drawn(at(4), at(1), { allDay: true }), "12-22 0:00, 12-25 0:00");
  const whole = drawnEntry(draftOf(daysFrom("2026-12-21", 7), at(4), at(1), true, berlin), calendar, berlin);
  assert.deepEqual([whole.event.start, whole.event.end, whole.lastDay], ["2026-12-22", "2026-12-26", "2026-12-25"]);
});

test("a new event when the clocks change", () => {
  const first = "2026-03-23";
  assert.equal(drawn(at(6, 90), at(6, 230), { first }), "03-29 1:30, 03-29 4:00");
  // From two to three, there is nothing on this day.
  assert.equal(drawn(at(6, 125), at(6, 160), { first }), "03-29 3:00, 03-29 3:45");
  assert.equal(drawn(at(6, 165), at(6, 170), { first }), "03-29 3:45, 03-29 4:00");
  assert.equal(drawn(at(6, 90), at(6, 170), { first: "2026-10-19" }), "10-25 1:30, 10-25 3:00");
});

test("the form for what was pulled", () => {
  const days = daysFrom("2026-12-21", 7);
  const fresh = newValues("2026-12-01", 540, berlin, 3);
  const timed = draftValues(fresh, draftOf(days, at(3, 1380), at(4, 50), false, berlin));
  assert.deepEqual([timed.startDay, timed.startTime, timed.endDay, timed.endTime, timed.allDay], ["2026-12-24", "23:00", "2026-12-25", "01:00", false]);
  assert.deepEqual(timed.weekdays, newValues("2026-12-24", 540, berlin, 3).weekdays);
  const whole = draftValues(fresh, draftOf(days, at(1), at(3), true, berlin));
  assert.deepEqual([whole.startDay, whole.endDay, whole.allDay, whole.startTime], ["2026-12-22", "2026-12-24", true, "09:00"]);
});
