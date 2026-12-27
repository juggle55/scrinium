import assert from "node:assert/strict";
import process from "node:process";
import test from "node:test";
import { afterDays, awayPresets, daysOf, fromField, mondayMorning, sendPresets, toField, tomorrowMorning } from "./sendLater.ts";

process.env.TZ = "Europe/Berlin";

const iso = (date?: Date) => date?.toISOString();

test("tomorrow morning, also over the change to and from summer time", () => {
  assert.equal(iso(tomorrowMorning(new Date("2026-12-24T22:00:00+01:00"))), "2026-12-25T07:00:00.000Z");
  assert.equal(iso(tomorrowMorning(new Date("2026-03-28T12:00:00+01:00"))), "2026-03-29T06:00:00.000Z");
  assert.equal(iso(tomorrowMorning(new Date("2026-10-24T12:00:00+02:00"))), "2026-10-25T07:00:00.000Z");
  assert.equal(iso(tomorrowMorning(new Date("2026-12-31T00:10:00+01:00"))), "2027-01-01T07:00:00.000Z");
});

test("Monday morning is never today", () => {
  assert.equal(iso(mondayMorning(new Date("2026-12-24T12:00:00+01:00"))), "2026-12-28T07:00:00.000Z"); // Thursday
  assert.equal(iso(mondayMorning(new Date("2026-12-27T12:00:00+01:00"))), "2026-12-28T07:00:00.000Z"); // Sunday
  assert.equal(iso(mondayMorning(new Date("2026-12-28T06:00:00+01:00"))), "2027-01-04T07:00:00.000Z"); // Monday
  assert.equal(iso(mondayMorning(new Date("2026-03-27T12:00:00+01:00"))), "2026-03-30T06:00:00.000Z"); // summer time in between
});

const named = (list: { name: string; date: Date }[]) => list.map((p) => `${p.name} ${iso(p.date)}`);

test("when to send something", () => {
  assert.deepEqual(named(sendPresets(new Date("2026-12-24T09:00:00+01:00"))), ["tomorrow 2026-12-25T07:00:00.000Z", "monday 2026-12-28T07:00:00.000Z"]);
  assert.deepEqual(named(sendPresets(new Date("2026-12-27T09:00:00+01:00"))), ["tomorrow 2026-12-28T07:00:00.000Z"]);
});

test("when something comes back that was put away", () => {
  assert.deepEqual(named(awayPresets(new Date("2026-12-24T09:00:00+01:00"))), [ // Thursday
    "evening 2026-12-24T17:00:00.000Z", "tomorrow 2026-12-25T07:00:00.000Z", "weekend 2026-12-26T08:00:00.000Z", "week 2026-12-28T07:00:00.000Z",
  ]);
  // Late, there is no evening any more. The weekend is only for days before it.
  assert.deepEqual(named(awayPresets(new Date("2026-12-26T18:00:00+01:00"))), ["tomorrow 2026-12-27T07:00:00.000Z", "week 2026-12-28T07:00:00.000Z"]);
  assert.deepEqual(named(awayPresets(new Date("2026-12-27T17:59:00+01:00"))), ["evening 2026-12-27T17:00:00.000Z", "tomorrow 2026-12-28T07:00:00.000Z"]);
  // Summer time begins in between.
  assert.deepEqual(named(awayPresets(new Date("2026-03-27T19:00:00+01:00"))), ["tomorrow 2026-03-28T07:00:00.000Z", "weekend 2026-03-28T08:00:00.000Z", "week 2026-03-30T06:00:00.000Z"]);
});

test("days to wait for an answer", () => {
  assert.deepEqual(afterDays(3), { afterSeconds: 259_200 });
  assert.equal(daysOf(604_800), 7);
});

test("reads and writes the field", () => {
  const now = new Date("2026-03-28T12:00:00+01:00");
  assert.equal(toField(new Date("2026-03-29T06:05:00Z")), "2026-03-29T08:05");
  assert.equal(iso(fromField("2026-03-29T08:05", now)), "2026-03-29T06:05:00.000Z");
  assert.equal(iso(fromField("2026-03-29T02:30", now)), "2026-03-29T01:30:00.000Z"); // an hour that does not exist
  assert.equal(fromField("2026-03-28T11:59", now), undefined);
  assert.equal(fromField("", now), undefined);
});
