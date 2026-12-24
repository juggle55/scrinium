import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { addLanguage, setLanguage } from "../i18n/index.ts";
import { colors, describeReminder, describeRule, findLinks, luminance } from "./words.ts";

addLanguage("de", JSON.parse(readFileSync("locales/de.json", "utf8")));

test("rules in words", () => {
  for (const [rule, want] of [
    ["FREQ=DAILY", "Every day"],
    ["freq=daily;interval=3;count=5", "Every 3 days, 5 times"],
    ["FREQ=WEEKLY;INTERVAL=2;BYDAY=MO", "Every 2 weeks on Monday"],
    ["FREQ=WEEKLY;WKST=MO;BYDAY=FR,MO,WE", "Every week on Monday, Wednesday and Friday"],
    ["FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR", "Every weekday, Monday to Friday"],
    ["FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TU,WE,TH,FR", "Every 2 weeks from Monday to Friday"],
    ["FREQ=MONTHLY;BYDAY=-1FR", "Every month on the last Friday"],
    ["FREQ=MONTHLY;BYDAY=TU;BYSETPOS=2", "Every month on the second Tuesday"],
    ["FREQ=MONTHLY;BYMONTHDAY=1,15", "Every month on day 1 and day 15"],
    ["FREQ=MONTHLY;BYMONTHDAY=-1", "Every month on the last day"],
    ["FREQ=YEARLY", "Every year"],
    ["FREQ=YEARLY;BYMONTH=11;BYDAY=4TH", "Every year on the fourth Thursday of November"],
    ["FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=29", "Every year on day 29 of February"],
    ["FREQ=DAILY;UNTIL=20260104", "Every day until <2026-01-04>"],
    ["FREQ=DAILY;UNTIL=20260104T230000Z", "Every day until <2026-01-05>"],
    // Nothing wrong is better than something nice.
    ["FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1", "Repeats"],
    ["FREQ=YEARLY;BYWEEKNO=20", "Repeats"],
    ["FREQ=YEARLY;BYDAY=20MO", "Repeats"],
    ["FREQ=DAILY;BYHOUR=9,17", "Repeats"],
    ["FREQ=SECONDLY", "Repeats"],
    ["FREQ=DAILY;INTERVAL=x", "Repeats"],
    ["FREQ=DAILY;COUNT=x", "Repeats"],
    ["nonsense", "Repeats"],
  ]) {
    assert.equal(describeRule(rule, "Europe/Berlin", (day) => `<${day}>`), want, rule);
  }
});

test("rules in German", () => {
  setLanguage("de", []);
  for (const [rule, want] of [
    ["FREQ=HOURLY", "Jede Stunde"],
    ["FREQ=DAILY", "Jeden Tag"],
    ["FREQ=DAILY;INTERVAL=3;COUNT=5", "Alle 3 Tage, 5-mal"],
    ["FREQ=DAILY;COUNT=1", "Jeden Tag, einmal"],
    ["FREQ=WEEKLY", "Jede Woche"],
    ["FREQ=WEEKLY;BYDAY=TU", "Jeden Dienstag"],
    ["FREQ=DAILY;BYDAY=TU", "Jeden Dienstag"],
    ["FREQ=WEEKLY;INTERVAL=2;BYDAY=TU", "Jeden zweiten Dienstag"],
    ["FREQ=WEEKLY;INTERVAL=3;BYDAY=TU", "Alle 3 Wochen am Dienstag"],
    ["FREQ=WEEKLY;BYDAY=FR,MO,WE", "Jede Woche am Montag, Mittwoch und Freitag"],
    ["FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR", "Jede Woche von Montag bis Freitag"],
    ["FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TU,WE,TH,FR", "Alle 2 Wochen von Montag bis Freitag"],
    ["FREQ=MONTHLY;BYDAY=-1FR", "Jeden Monat am letzten Freitag"],
    ["FREQ=MONTHLY;BYDAY=TU;BYSETPOS=2", "Jeden Monat am zweiten Dienstag"],
    ["FREQ=MONTHLY;INTERVAL=2;BYMONTHDAY=1,15", "Alle 2 Monate am 1. und 15."],
    ["FREQ=MONTHLY;BYMONTHDAY=-1", "Jeden Monat am letzten Tag"],
    ["FREQ=YEARLY", "Jedes Jahr"],
    ["FREQ=YEARLY;BYMONTH=11;BYDAY=4TH", "Jedes Jahr am vierten Donnerstag im November"],
    ["FREQ=YEARLY;BYMONTH=12;BYMONTHDAY=24", "Jedes Jahr am 24. Dezember"],
    ["FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=-1", "Jedes Jahr am letzten Tag im Februar"],
    ["FREQ=YEARLY;BYMONTH=3,9;BYMONTHDAY=15", "Jedes Jahr am 15. im März und September"],
    ["FREQ=YEARLY;BYMONTH=1,7", "Jedes Jahr im Januar und Juli"],
    ["FREQ=DAILY;UNTIL=20260104", "Jeden Tag bis <2026-01-04>"],
    ["FREQ=YEARLY;BYWEEKNO=20", "Wiederholt sich"],
  ]) {
    assert.equal(describeRule(rule, "Europe/Berlin", (day) => `<${day}>`), want, rule);
  }
  assert.deepEqual(
    [0, 60, 900, 3600, 86400, 172800, 604800, -600, -172800].map(describeReminder),
    ["Zum Beginn", "1 Minute vorher", "15 Minuten vorher", "1 Stunde vorher", "1 Tag vorher", "2 Tage vorher", "1 Woche vorher", "10 Minuten nach dem Beginn", "2 Tage nach dem Beginn"],
  );
  setLanguage("en", []);
});

test("reminders", () => {
  assert.deepEqual(
    [0, 60, 900, 5400, 3600, 86400, 172800, 604800, -600].map(describeReminder),
    ["At the start", "1 minute before", "15 minutes before", "90 minutes before", "1 hour before", "1 day before", "2 days before", "1 week before", "10 minutes after the start"],
  );
});

test("links", () => {
  const links = (text: string) => findLinks(text).flatMap((p) => p.href ?? []);
  assert.deepEqual(findLinks("See https://example.test/a?b=1. Bye"), [
    { text: "See " },
    { text: "https://example.test/a?b=1", href: "https://example.test/a?b=1" },
    { text: ". Bye" },
  ]);
  assert.deepEqual(links("(https://example.test/x_(y)), <http://a.test/>, mailto:a@example.test!"), [
    "https://example.test/x_(y)",
    "http://a.test/",
    "mailto:a@example.test",
  ]);
  for (const bad of ["javascript:alert(1)", "javascript:https://x", "data:text/html,x", "file:///etc", "ftp://x.test", "www.example.test", "https://", "xhttp://a.test", ""]) {
    const parts = findLinks(bad);
    assert.equal(parts.map((p) => p.text).join(""), bad);
    assert.ok(parts.every((p) => !p.href || /^https?:\/\/x$|^https:\/\/x\/$/.test(p.href)), bad);
  }
  const long = "https://a.test/" + ")".repeat(50_000);
  const start = Date.now();
  findLinks(long);
  assert.ok(Date.now() - start < 1000, "slow");
});

test("text stays readable on every colour", () => {
  assert.deepEqual(colors("#3366cc80"), { backgroundColor: "#3366cc", color: "#ffffff" });
  assert.equal(colors("#ffee00").color, "#000000");
  assert.equal(colors("").backgroundColor, "#1f4e79");
  assert.equal(colors("red;background:url(x)").backgroundColor, "#1f4e79");
  for (let i = 0; i < 0x1000; i++) {
    const color = "#" + i.toString(16).padStart(3, "0").replace(/./g, "$&$&");
    const c = colors(color);
    const [a, b] = [luminance(c.backgroundColor), luminance(c.color)].sort((x, y) => y - x);
    assert.ok((a + 0.05) / (b + 0.05) >= 4.5, color);
  }
});
