import test from "node:test";
import assert from "node:assert/strict";
import * as d from "./dates.ts";

test("days, months and years", () => {
  assert.equal(d.addDays("2026-12-31", 1), "2027-01-01");
  assert.equal(d.addDays("2028-02-28", 1), "2028-02-29");
  assert.equal(d.addDays("2026-03-01", -1), "2026-02-28");
  assert.equal(d.daysBetween("2026-03-28", "2026-03-30"), 2);
  for (const [day, n, want] of [
    ["2026-01-31", 1, "2026-02-28"],
    ["2028-01-31", 1, "2028-02-29"],
    ["2028-02-29", 12, "2029-02-28"],
    ["2026-12-15", 1, "2027-01-15"],
    ["2026-01-15", -1, "2025-12-15"],
    ["2026-01-15", -13, "2024-12-15"],
  ] as const) {
    assert.equal(d.addMonths(day, n), want, `${day} ${n}`);
  }
});

test("which texts are days", () => {
  for (const good of ["2026-12-23", "2028-02-29", "1970-01-01"]) {
    assert.ok(d.isDay(good), good);
  }
  for (const bad of ["", "2026-02-29", "2026-13-01", "2026-1-1", "0002-01-01", "2026-12-23T00:00", "x"]) {
    assert.ok(!d.isDay(bad), bad);
  }
});

test("weeks", () => {
  assert.equal(d.weekday("2026-12-23"), 3);
  assert.equal(d.weekday("2026-12-27"), 7);
  assert.equal(d.startOfWeek("2026-12-27", 1), "2026-12-21");
  assert.equal(d.startOfWeek("2026-12-27", 7), "2026-12-27");
  assert.equal(d.startOfWeek("2026-12-25", 6), "2026-12-19");
  for (const [day, week] of [
    ["2026-12-31", 53],
    ["2027-01-03", 53],
    ["2027-01-04", 1],
    ["2024-12-30", 1],
    ["2026-01-01", 1],
    ["2023-01-01", 52],
    ["2028-02-29", 9],
  ] as const) {
    assert.equal(d.isoWeek(day), week, day);
  }
  assert.equal(d.weekNumber(d.daysFrom("2026-12-27", 7)), 53); // from Sunday
  assert.equal(d.weekStart("de-DE"), 1);
  assert.equal(d.weekStart("en-US"), 7);
  assert.equal(d.weekStart("not a language"), 1);
});

test("clocks in several zones", () => {
  const at = (iso: string, zone: string) => {
    const w = d.wall(Date.parse(iso), zone);
    return `${w.day} ${w.minutes}`;
  };
  assert.equal(at("2026-01-01T10:30:00Z", "Pacific/Kiritimati"), "2026-01-02 30");
  assert.equal(at("2026-01-01T04:30:00Z", "America/New_York"), "2025-12-31 1410");
  assert.equal(at("2026-01-01T18:30:00Z", "Asia/Kathmandu"), "2026-01-02 15");
  assert.equal(at("2026-03-29T00:59:00Z", "Europe/Berlin"), "2026-03-29 119");
  assert.equal(at("2026-03-29T01:00:00Z", "Europe/Berlin"), "2026-03-29 180");
  assert.equal(at("2026-10-25T01:30:00Z", "Europe/Berlin"), "2026-10-25 150");
});

test("days with 23 and 25 hours", () => {
  const hours = (day: string, zone: string) => (d.startOfDay(d.addDays(day, 1), zone) - d.startOfDay(day, zone)) / 3_600_000;
  for (const [day, zone, want] of [
    ["2026-03-29", "Europe/Berlin", 23],
    ["2026-10-25", "Europe/Berlin", 25],
    ["2026-10-26", "Europe/Berlin", 24],
    ["2026-03-08", "America/New_York", 23],
    ["2026-11-01", "America/New_York", 25],
    ["2026-04-05", "Australia/Lord_Howe", 24.5],
    ["2026-01-01", "Pacific/Kiritimati", 24],
  ] as const) {
    assert.equal(hours(day, zone), want, `${day} ${zone}`);
  }
  // In Santiago and Cairo, this midnight does not exist.
  for (const [day, zone] of [["2026-09-06", "America/Santiago"], ["2026-04-24", "Africa/Cairo"]] as const) {
    assert.deepEqual(d.wall(d.startOfDay(day, zone), zone), { day, minutes: 60 });
    assert.equal(hours(day, zone), 23);
    assert.equal(d.wall(d.startOfDay(day, zone) - 1, zone).day, d.addDays(day, -1));
  }
});

test("every day of two years begins with itself", () => {
  for (const zone of ["Europe/Berlin", "America/New_York", "Pacific/Kiritimati", "Australia/Lord_Howe", "America/Santiago", "UTC"]) {
    for (const day of d.daysFrom("2026-01-01", 731)) {
      const start = d.startOfDay(day, zone);
      assert.equal(d.today(start, zone), day);
      assert.equal(d.today(start - 1, zone), d.addDays(day, -1));
    }
  }
});

test("views", () => {
  const ends = (days: string[]) => [days[0], days.at(-1), days.length];
  assert.deepEqual(ends(d.visibleDays("month", "2026-12-23", 1, false)), ["2026-11-30", "2027-01-10", 42]);
  assert.deepEqual(ends(d.visibleDays("month", "2027-02-10", 1, true)), ["2027-02-01", "2027-03-14", 42]);
  assert.deepEqual(ends(d.visibleDays("week", "2026-12-30", 1, false)), ["2026-12-28", "2027-01-03", 7]);
  assert.deepEqual(ends(d.visibleDays("week", "2026-12-30", 1, true)), ["2026-12-30", "2027-01-01", 3]);
  assert.deepEqual(d.visibleDays("day", "2026-12-30", 1, false), ["2026-12-30"]);
  assert.equal(d.move("month", "2026-01-31", 1, false), "2026-02-28");
  assert.equal(d.move("week", "2026-12-30", 1, false), "2027-01-06");
  assert.equal(d.move("week", "2026-12-30", -1, true), "2026-12-27");
  assert.equal(d.move("list", "2026-12-30", 1, true), "2027-01-29");
});
