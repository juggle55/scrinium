import assert from "node:assert/strict";
import test from "node:test";
import { longDate, nameList, shortDate } from "./format.ts";
import { addLanguage, setLanguage } from "./i18n/index.ts";

// Without a zone, times are those of this computer, wherever it is.
const now = new Date("2026-12-24T09:00:00");
const at = (time: string) => new Date(time).toISOString();

test("dates in lists get shorter the nearer they are", () => {
  setLanguage("en", ["en-GB"]);
  assert.equal(shortDate(at("2026-12-24T08:15:00"), now), "08:15");
  assert.equal(shortDate(at("2026-12-23T23:59:00"), now), "Yesterday"); // by the calendar, not by hours
  assert.equal(shortDate(at("2026-12-21T12:00:00"), now), "Mon");
  assert.equal(shortDate(at("2026-12-18T12:00:00"), now), "Fri");
  assert.equal(shortDate(at("2026-12-17T12:00:00"), now), "17 Dec");
  assert.equal(shortDate(at("2025-12-24T12:00:00"), now), "24 Dec 2025");
  assert.equal(shortDate(at("2026-12-25T12:00:00"), now), "25 Dec"); // someone's clock is wrong
});

test("dates over the days when clocks change", () => {
  setLanguage("en", ["en-GB"]);
  const spring = new Date("2026-03-30T00:30:00");
  assert.equal(shortDate(at("2026-03-29T00:10:00"), spring), "Yesterday");
  assert.equal(shortDate(at("2026-03-28T23:50:00"), spring), "Sat");
});

test("the date of an open message, in the words of the language", () => {
  setLanguage("en", ["en-GB"]);
  assert.equal(longDate(at("2026-12-24T08:15:00"), now), "Today, 08:15");
  assert.equal(longDate(at("2026-12-23T08:15:00"), now), "Yesterday, 08:15");
  assert.match(longDate(at("2026-12-01T08:15:00"), now), /^1 Dec 2026/);
  addLanguage("de", {});
  setLanguage("de", ["de-DE"]);
  assert.equal(longDate(at("2026-12-24T08:15:00"), now), "Heute, 08:15");
  assert.equal(nameList(["Robin", "Lea", "Max"]), "Robin, Lea und Max");
  setLanguage("en", ["en-GB"]);
  assert.equal(nameList(["Ada"]), "Ada");
});
