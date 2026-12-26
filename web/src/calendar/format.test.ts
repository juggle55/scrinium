import test from "node:test";
import assert from "node:assert/strict";
import { setLanguage } from "../i18n/index.ts";
import { visibleDays, type View } from "./dates.ts";
import { formatPeriod, formatWhen, formatYears } from "./format.ts";
import type { Entry } from "./layout.ts";

const title = (view: View, day: string, narrow = false) => formatPeriod(view, day, visibleDays(view, day, 1, narrow), narrow).replace(/[\u2009\u202f\u00a0]/g, " ");

test("the headings of periods", () => {
  setLanguage("en", ["en-GB"]);
  assert.equal(title("week", "2026-12-24"), "21 – 27 December 2026");
  assert.equal(title("week", "2026-12-31"), "28 Dec 2026 – 3 Jan 2027");
  assert.equal(title("month", "2026-12-24"), "December 2026");
  assert.match(title("day", "2026-12-24"), /^Thursday,? 24 December 2026$/);
});

test("on phones they are short", () => {
  setLanguage("en", ["en-GB"]);
  assert.equal(title("week", "2026-12-24", true), "24 – 26 Dec");
  assert.equal(title("list", "2026-12-24", true), "24 Dec – 22 Jan");
  assert.equal(formatYears(visibleDays("list", "2026-12-24", 1, true)).replace(/\s/g, ""), "2026–2027");
  assert.equal(formatYears(visibleDays("week", "2026-12-24", 1, true)), "2026");
});

test("when an event takes place, in full and short", () => {
  setLanguage("en", ["en-GB"]);
  const when = (event: object, lastDay: string, short?: boolean) =>
    formatWhen({ event, firstDay: "2026-12-24", lastDay } as Entry, "Europe/Berlin", short).replace(/\s/g, " ").replace(/ ?– ?/g, "–");
  const lunch = { start: "2026-12-24T11:00:00Z", end: "2026-12-24T12:30:00Z" };
  assert.match(when(lunch, "2026-12-24"), /^Thu,? 24 December 2026.* 12:00–13:30$/);
  assert.match(when(lunch, "2026-12-24", true), /^Thu,? 24 Dec,? 12:00–13:30$/);
  assert.match(when({ allDay: true }, "2026-12-26", true), /^Thu,? 24.*–Sat,? 26 Dec$/);
});
