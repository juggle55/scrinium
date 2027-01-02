// The pages of the calendar, and today's events next to the mail. screens.test.mjs runs them, in
// the same process.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, drawer, happens, inBrowser, phone, press, quiet, time, tooSmall, until, wide } from "../browser.mjs";
import { panel, pick } from "../panel.mjs";

const grandma = "1:";
const event = (key) => `document.querySelector('[data-view] [data-event="${key}"]')`;
const title = "all('[data-panel] h1, [data-panel] h2').at(-1)?.innerText";
const small = "document.querySelector('[role=grid]')";
const said = "document.querySelector('[data-bar] ~ [role=status], [data-bar] [role=status]').textContent";
const events = "[...document.querySelectorAll('[data-view] [data-event]')].filter(visible)";
const week = "/calendar/week/2026-12-24";
const loaded = async (page) => until(page, `${events}.length > 0`);
const openEvent = async (page, key) => {
  await until(page, event(key));
  await page.run(`${event(key)}.click()`);
  await until(page, `visible(document.querySelector('[data-panel] dl'))`);
};

/**
 * A clock that the test moves. goTo lets the time pass, with everything that waits for it.
 * sleepUntil is a computer that slept: nothing has run meanwhile.
 */
const ownClock = `{
  let skipped = 0;
  const Before = Date;
  window.Date = class extends Before {
    constructor(...args) { super(...(args.length ? args : [Before.now() + skipped])); }
    static now() { return Before.now() + skipped; }
  };
  const waiting = new Map();
  const [set, clear] = [window.setTimeout, window.clearTimeout];
  let last = 1e9;
  window.setTimeout = (run, ms = 0, ...args) => {
    if (ms < 1000) return set(run, ms, ...args);
    waiting.set(++last, { run: () => run(...args), at: Date.now() + ms });
    return last;
  };
  window.clearTimeout = (id) => { waiting.delete(id); clear(id); };
  window.sleepUntil = (moment) => { skipped += Before.parse(moment) - Date.now(); };
  window.goTo = (moment) => {
    const end = Before.parse(moment);
    for (;;) {
      const [id, next] = [...waiting].filter(([, w]) => w.at <= end).sort((a, b) => a[1].at - b[1].at)[0] ?? [];
      if (!next) break;
      waiting.delete(id);
      skipped += Math.max(0, next.at - Date.now());
      next.run();
    }
    skipped += end - Date.now();
  };
}`;

describe("the pages of the calendar", { concurrency: 4 }, () => {
for (const [width, want] of Object.entries({
  390: { rail: false, column: false, bottom: true, menu: true, month: false, date: true, floating: true, view: true, panel: false },
  768: { rail: true, column: false, bottom: false, menu: true, month: false, date: false, floating: false, view: true, panel: false },
  1024: { rail: true, column: false, bottom: false, menu: true, month: false, date: false, floating: false, view: true, panel: false },
  1280: { rail: true, column: true, bottom: false, menu: false, month: true, date: false, floating: false, view: true, panel: false },
  1600: { rail: true, column: true, bottom: false, menu: false, month: true, date: false, floating: false, view: true, panel: false },
})) {
  const see = `({
    rail: !!rail(), column: all("nav").some((n) => n.getAttribute("aria-label") === "Kalender"), bottom: all("nav").some((n) => n.getAttribute("aria-label") === "Seiten"),
    menu: all("[data-menu]").length === 1, month: visible(${small}), date: all("header input[type=date], header ~ div > input[type=date]").length === 1,
    floating: all("[data-floating]").length === 1, view: all("[data-view]").length === 1, panel: all("[data-panel]").length === 1,
  })`;
  const alone = "[all('main').length, all('h1').length, document.documentElement.scrollWidth <= innerWidth].join()";
  const name = Number(width) < 768 ? "24. Dez. – 22. Jan." : "21.–27. Dezember 2026";
  inBrowser(`what shows where at ${width} px`, "/calendar", { width: Number(width), height: 844 }, async (page) => {
    await loaded(page);
    assert.equal(await ask(page, "location.pathname"), Number(width) < 768 ? "/calendar/list/2026-12-24" : week);
    assert.deepEqual(await ask(page, see), want);
    assert.equal(await ask(page, "heading()"), name);
    assert.ok(await ask(page, "!!button('Neuer Termin')"));
    assert.equal(await ask(page, "all('button[aria-pressed]').map((b) => b.innerText).join()"), "Monat,Woche,Tag,Liste");
    assert.equal(await ask(page, alone), "1,1,true");

    // Next to the view, in its place, or on all of a phone.
    const besides = Number(width) >= 1024;
    const open = { ...want, panel: true, view: besides, ...(width === "390" && { menu: false, bottom: false, date: false, floating: false }) };
    await openEvent(page, grandma);
    assert.deepEqual(await ask(page, see), open);
    assert.equal(await ask(page, "heading()"), width === "390" ? "Christmas with Grandma" : name);
    assert.equal(await ask(page, alone), "1,1,true");
    const wideness = await ask(page, `Math.round(${panel}.getBoundingClientRect().width)`);
    assert.equal(wideness, besides ? 400 : Number(width) - (width === "390" ? 0 : 65));

    await click(page, "Termin ändern");
    await until(page, `${panel}.querySelector('form input')?.value === 'Christmas with Grandma' || document.querySelector('[data-panel] form select')`);
    assert.deepEqual(await ask(page, see), open);
    assert.equal(await ask(page, alone), "1,1,true");
    const save = `all("[data-buttons] button").at(-1).getBoundingClientRect()`;
    assert.ok(await ask(page, `${save}.bottom <= innerHeight && ${save}.height >= 44`));
  });
}

for (const width of [320, 390, 768, 1024, 1200, 1440]) {
  inBrowser(`long names and titles do not scroll sideways in the calendar at ${width} px`, "/calendar/week/2026-12-30", { width, height: 700 }, async (page) => {
    await loaded(page);
    const fits = async (what) => {
      const out = await ask(page, `[document.documentElement.scrollWidth - innerWidth, ...all("main, [data-view], [data-panel], [data-panel] > div, header").filter((el) => el.scrollWidth > el.clientWidth + 1).map((el) => el.outerHTML.slice(0, 120))]`);
      assert.deepEqual(out, [0], what);
      // The heading is never cut, whatever the period.
      assert.deepEqual(await ask(page, "all('header h1, header h1 span').filter((h) => h.scrollWidth > h.clientWidth + 1).map((h) => h.innerText)"), [], what);
    };
    for (const path of ["week/2026-12-30", "week/2026-12-24", "month/2026-09-01", "list/2026-12-24", "day/2026-09-24"]) {
      await ask(page, `(history.pushState(null, "", "/calendar/${path}"), dispatchEvent(new Event("popstate")))`);
      await until(page, `document.querySelector('[data-view]').dataset.view === "${path.split("/")[0]}"`);
      await fits(path);
    }
    await ask(page, `(history.pushState(null, "", "/calendar/list/2026-12-24"), dispatchEvent(new Event("popstate")))`);
    await openEvent(page, grandma);
    await fits("event");
    if (width < 1200 && width >= 768) {
      await ask(page, "all('[data-menu]')[0].click()");
      await until(page, drawer);
      assert.equal(await ask(page, `${drawer}.scrollWidth <= ${drawer}.clientWidth + 1`), true, "drawer");
    }
  }, { long: true });
}

const days = `[...${small}.querySelectorAll('[data-day]')]`;
const month = `${small}.parentElement.querySelector('h2').innerText`;
inBrowser("the small month", week, wide, async (page) => {
  await until(page, `${small}?.querySelector('[data-day="2026-12-22"] .bg-calendar')`);
  // Weeks begin on Monday here.
  assert.equal(await ask(page, `[${days}.length, ${days}[0].dataset.day, ${small}.querySelector('[role=columnheader]').ariaLabel].join()`), "42,2026-11-30,Montag");
  assert.equal(await ask(page, `[...${small}.querySelectorAll('[aria-selected=true] [data-day]')].map((b) => Number(b.dataset.day.slice(8))).join()`), "21,22,23,24,25,26,27");
  assert.equal(await ask(page, `${small}.querySelector('[aria-current=date]').ariaLabel`), "Donnerstag, 24. Dezember 2026, heute, 4 Termine");
  assert.equal(await ask(page, `${small}.querySelector('[data-day="2026-12-20"]').ariaLabel`), "Sonntag, 20. Dezember 2026, 0 Termine");
  // On both days of an event that takes two of them.
  assert.equal(await ask(page, `${small}.querySelector('[data-day="2026-12-25"]').ariaLabel`), "Freitag, 25. Dezember 2026, 1 Termin");
  assert.equal(await ask(page, `${small}.querySelector('[data-day="2026-12-26"]').ariaLabel`), "Samstag, 26. Dezember 2026, 2 Termine");

  // Its own arrows leave the view alone.
  await ask(page, `${small}.parentElement.querySelector('button[aria-label="Nächster Monat"]').click()`);
  await until(page, `${month} === "Januar 2027" && ${small}.querySelector('[data-day="2027-01-08"] .bg-calendar')`);
  assert.equal(await ask(page, "location.pathname + heading()"), `${week}21.–27. Dezember 2026`);
  await ask(page, `${small}.querySelector('[data-day="2027-01-08"]').click()`);
  await until(page, "location.pathname === '/calendar/week/2027-01-08' && heading() === '4.–10. Januar 2027'");

  // It follows the view, and keeps the view that is open.
  await page.press("m");
  await until(page, "location.pathname === '/calendar/month/2027-01-08'");
  assert.equal(await ask(page, `${small}.querySelectorAll('[aria-selected=true]').length`), 31);
  await page.press("k");
  await until(page, `${month} === "Dezember 2026"`);
  await ask(page, `${small}.querySelector('[data-day="2026-12-03"]').click()`);
  await until(page, "location.pathname === '/calendar/month/2026-12-03'");

  // Hidden calendars do not count.
  await ask(page, `[...document.querySelectorAll('nav label')].find((l) => l.innerText.trim() === "Work").click()`);
  await until(page, `!${small}.querySelector('[data-day="2026-12-22"] .bg-calendar') && ${small}.querySelector('[data-day="2026-12-21"] .bg-calendar')`);
});

inBrowser("weeks that begin on Sunday", week, { ...wide, language: "en-US" }, async (page) => {
  await loaded(page);
  assert.equal(await ask(page, `[${days}[0].dataset.day, ${days}[6].dataset.day, ${small}.querySelectorAll('[role=columnheader]')[0].ariaLabel].join()`), "2026-11-29,2026-12-05,Sonntag");
  assert.equal(await ask(page, `[...${small}.querySelectorAll('[aria-selected=true] [data-day]')].map((b) => Number(b.dataset.day.slice(8))).join()`), "20,21,22,23,24,25,26");
});

inBrowser("the arrow keys in the small month, into the next year", week, wide, async (page) => {
  await loaded(page);
  assert.equal(await ask(page, `${days}.filter((b) => b.tabIndex === 0).map((b) => b.dataset.day).join()`), "2026-12-24");
  await ask(page, `${small}.querySelector('[data-day="2026-12-24"]').focus()`);
  const at = (day) => until(page, `document.activeElement.dataset.day === "${day}" && ${days}.filter((b) => b.tabIndex === 0).length === 1`);
  for (const [key, day] of [["ArrowDown", "2026-12-31"], ["ArrowRight", "2027-01-01"], ["ArrowLeft", "2026-12-31"], ["PageDown", "2027-01-31"], ["PageUp", "2026-12-31"], ["Home", "2026-12-28"], ["End", "2027-01-03"], ["ArrowUp", "2026-12-27"]]) {
    await page.press(key);
    await at(day);
  }
  assert.equal(await ask(page, "location.pathname"), week); // nothing was chosen yet
  await page.press("Enter");
  await until(page, "location.pathname === '/calendar/week/2026-12-27'");
});

inBrowser("the drawer with the small month", week, { width: 1024 }, async (page) => {
  await loaded(page);
  for (const [day, path] of [["2026-12-30", "/calendar/week/2026-12-30"], ["2026-12-30", "/calendar/week/2026-12-30"]]) {
    await press(page, "all('h1 [data-menu]')[0]"); // the title opens it
    await until(page, `${drawer}?.querySelector('[data-day="${day}"]')`);
    await ask(page, `${drawer}.querySelector('[data-day="${day}"]').click()`);
    await until(page, `!document.querySelector('dialog[open]') && !history.state?.drawer && location.pathname === "${path}"`);
  }
  await page.run("history.back()");
  await until(page, `location.pathname === "${week}"`);
  assert.equal(await ask(page, "!!document.querySelector('dialog[open]')"), false);
  await click(page, "Neuer Termin"); // in the rail
  await until(page, `visible(${panel}) && ${panel}.ariaLabel === "Neuer Termin"`);
});

inBrowser("the drawer on phones has the calendars, and the settings", "/calendar", phone, async (page) => {
  await loaded(page);
  await ask(page, "all('[data-menu]')[0].click()");
  await until(page, `${drawer}?.innerText.includes("Holidays")`);
  assert.deepEqual(await ask(page, `[${drawer}.innerText.includes("Einstellungen"), !!${drawer}.querySelector("[role=grid]"), !!${drawer}.querySelector("[aria-label='nur lesen']")]`), [true, false, true]);
});

inBrowser("shortcuts of the calendar", week, wide, async (page) => {
  await loaded(page);
  const goes = async (key, path) => {
    await page.press(key);
    await until(page, `location.pathname === "/calendar/${path}"`);
  };
  await goes("j", "week/2026-12-31");
  // Moving is announced, with the whole period.
  await until(page, `${said}.startsWith("28. Dez. 2026 – 3. Jan. 2027 · KW 53")`);
  await goes("k", "week/2026-12-24");
  await goes("k", "week/2026-12-17");
  await goes("t", "week/2026-12-24");
  await goes("m", "month/2026-12-24");
  await until(page, `${said}.startsWith("Dezember 2026")`);
  await goes("d", "day/2026-12-24");
  await goes("j", "day/2026-12-25");
  await goes("l", "list/2026-12-25");
  await goes("w", "week/2026-12-25");
  await page.press("c");
  await until(page, `${panel}?.ariaLabel === "Neuer Termin" && document.activeElement.tagName === "INPUT"`);
  // Today is in view: at the next full hour.
  assert.deepEqual(await ask(page, `[${panel}.querySelector("input[type=date]").value, ${panel}.querySelector("input[type=time]").value]`), ["2026-12-24", "10:00"]);
  await page.press("Escape");
  await until(page, `!${panel}`);
  await openEvent(page, grandma);
  await page.press("Escape");
  // The focus is on the event again.
  await until(page, `!${panel} && document.activeElement.dataset.event === "${grandma}"`);
  await page.press("?");
  await until(page, "document.querySelector('dialog[open]')?.innerText.includes('Im Kalender')");
  await page.press("Escape");
  await until(page, "!document.querySelector('dialog[open]')");
  await page.press("/");
  await until(page, "location.pathname === '/search'");
});

inBrowser("the view stays where it is next to an event", week, { width: 1280, height: 700 }, async (page) => {
  await until(page, event("9:2026-12-21T17:00:00.000Z"));
  const top = `[document.querySelector('[data-view] > div').scrollTop, document.querySelector('[data-view] > div').getBoundingClientRect().top].join()`;
  await ask(page, "document.querySelector('[data-view] > div').scrollTop = 500");
  const before = await ask(page, top);
  assert.ok(before.startsWith("500,"), before);
  await openEvent(page, grandma);
  assert.equal(await ask(page, top), before);
  assert.equal(await ask(page, "heading()"), "21.–27. Dezember 2026");
  await click(page, "Schließen");
  await until(page, `!${panel}`);
  assert.equal(await ask(page, top), before);
});

inBrowser("back from an event on a phone leads to the same place in the list", "/calendar", { width: 390, height: 600 }, async (page) => {
  await until(page, event("11:"));
  const scroller = "document.querySelector('[data-view] > div')";
  await ask(page, `${scroller}.scrollTop = 420`);
  const before = await ask(page, `${scroller}.scrollTop`);
  assert.ok(before > 300, before);
  await openEvent(page, "11:");
  assert.equal(await ask(page, title), "Fireworks with Mia");
  await click(page, "Zurück zum Kalender");
  await until(page, `!${panel} && visible(${scroller})`);
  assert.equal(await ask(page, `${scroller}.scrollTop`), before);
});

inBrowser("a click on a free time creates an event there, and undo brings it back", week, wide, async (page, api) => {
  await loaded(page);
  const [x, y] = await ask(page, `(() => {
    const [hours] = [...document.querySelectorAll("[data-view] .relative.border-l")].slice(4);
    const r = hours.getBoundingClientRect();
    return [r.x + r.width / 2, r.y + 13.6 * 48];
  })()`);
  await page.clickAt(x, y);
  await until(page, `${panel}?.querySelector("input[type=time]")`);
  assert.deepEqual(await ask(page, `[${panel}.querySelector("input[type=date]").value, ${panel}.querySelector("input[type=time]").value]`), ["2026-12-25", "13:30"]);
  await until(page, "document.activeElement.maxLength === 250");
  await page.type("Spaziergang");
  await click(page, "Speichern");
  await until(page, `${title} === "Spaziergang" && [...document.querySelectorAll('[data-view] [data-event]')].some((e) => e.innerText.startsWith("Spaziergang"))`);
  assert.equal(api.events.at(-1).start, "2026-12-25T12:30:00.000Z");
  await click(page, "Löschen");
  await until(page, `!${panel} && button("Rückgängig")`);
  assert.equal(api.events.some((e) => e.title === "Spaziergang"), false);
  await click(page, "Rückgängig");
  await until(page, `[...document.querySelectorAll('[data-view] [data-event]')].some((e) => e.innerText.startsWith("Spaziergang"))`);
});

inBrowser("one event of a series, or all of them", week, wide, async (page, api) => {
  const key = "2:2026-12-22T09:00:00.000Z";
  await openEvent(page, key);
  await click(page, "Termin ändern");
  await until(page, "document.querySelector('dialog[open]')?.innerText.includes('Alle Termine')");
  await click(page, "Nur diesen Termin");
  await until(page, `${panel}?.ariaLabel === "Nur diesen Termin ändern" && ${panel}.querySelector("form")`);
  await click(page, "Abbrechen");
  await until(page, `${panel}?.ariaLabel === "Termin"`);
  await click(page, "Löschen");
  await click(page, "Nur diesen Termin");
  await until(page, `!${panel} && !${event(key)}`);
  assert.equal(api.events.filter((e) => e.eventId === 2).length, 12);
  const { only } = JSON.parse(api.asked.findLast((a) => a.startsWith("DELETE /calendar/events/2 ")).slice("DELETE /calendar/events/2 ".length));
  assert.equal(only, true);
});

inBrowser("participants, time zone and repetition in the form", week, wide, async (page, api) => {
  await loaded(page);
  await page.press("c");
  await until(page, "document.activeElement.maxLength === 250");
  await page.type("Chess");
  await pick(page, "Zeitzone", "America/New_York");
  await pick(page, "Wiederholen", "week");
  const weekday = (name) => `${panel}.querySelector("button[aria-label=${name}]")`;
  await until(page, weekday("Freitag"));
  await page.run(`${weekday("Freitag")}.click()`);
  await until(page, `${weekday("Freitag")}.ariaPressed === "true" && ${weekday("Donnerstag")}.ariaPressed === "true"`);
  await ask(page, `${panel}.querySelector("[role=combobox]").focus()`);
  await page.type("mia@example.org, ");
  await until(page, `button("mia@example.org entfernen")`);
  await click(page, "Speichern und senden");
  await until(page, `${title} === "Chess"`);
  const { title: name, times, repeat, attendees } = JSON.parse(api.asked.findLast((a) => a.startsWith("POST /calendar/events {")).slice("POST /calendar/events ".length));
  assert.deepEqual([name, times.start, times.timeZone, repeat.unit, repeat.weekdays, attendees.map((p) => p.addr)], ["Chess", "2026-12-24T10:00", "America/New_York", "week", [3, 4], ["mia@example.org"]]);
  // Next to the time here, there is the one of the event.
  await until(page, `${panel}.innerText.includes("16:00") && ${panel}.innerText.includes("America/New York")`);
});

inBrowser("a series from one event on", week, wide, async (page, api) => {
  await openEvent(page, "2:2026-12-22T09:00:00.000Z");
  await click(page, "Termin ändern");
  await click(page, "Diesen und alle folgenden");
  await until(page, `${panel}?.querySelector("form input")`);
  await ask(page, `${panel}.querySelector("form input").focus()`);
  await page.type(" neu");
  await click(page, "Speichern");
  await until(page, `${title}?.includes("neu")`);
  const { following, only } = JSON.parse(api.asked.findLast((a) => a.startsWith("PUT /calendar/events/2 ")).slice("PUT /calendar/events/2 ".length));
  assert.deepEqual([following, only], [true, false]);
});

/** The middle of the event, its lower edge, and the size of an hour and of a day in the week. */
const placeOf = (page, key) => ask(page, `(() => {
  const r = ${event(key)}.getBoundingClientRect();
  const day = document.querySelectorAll("[data-view] .relative.border-l")[1]?.getBoundingClientRect().width ?? 0;
  return { x: r.x + r.width / 2, y: r.y + Math.min(12, r.height / 2), end: r.bottom - 2, hour: 48, day };
})()`);
const breakfast = "5:";
const meetings = "2:2026-12-22T09:00:00.000Z";
const at = (api, id) => api.events.filter((e) => e.eventId === id).map((e) => `${e.start.slice(0, 16)}-${e.end.slice(11, 16)}`);
const puts = (api) => api.asked.filter((a) => a.startsWith("PUT /calendar/events/")).map((a) => JSON.parse(a.slice(a.indexOf("{"))));
/** Pulls an event by days and hours, and lets it go. */
const pull = async (page, key, days, hours, edge = "y") => {
  await until(page, event(key));
  const p = await placeOf(page, key);
  await page.mouse(["down", p.x, p[edge]], ["move", p.x + 3, p[edge] + 5], ["move", p.x + days * p.day, p[edge] + hours * p.hour], ["up", p.x + days * p.day, p[edge] + hours * p.hour]);
};
const settled = (page) => until(page, "!document.querySelector('[data-pending]') && !document.querySelector('.cursor-grabbing')");

inBrowser("pulling an event to another day and time, and undo", week, wide, async (page, api) => {
  await until(page, event(breakfast));
  const p = await placeOf(page, breakfast);
  await page.mouse(["down", p.x, p.y], ["move", p.x + 4, p.y + 8], ["move", p.x + p.day, p.y + 2 * p.hour]);
  // It shows where it would go, before anything is stored.
  await until(page, `document.querySelector('[data-pending]')?.innerText.includes("09:30") && document.querySelector(".cursor-grabbing")`);
  const there = await placeOf(page, breakfast);
  assert.ok(Math.abs(there.y - p.y - 2 * p.hour) < 2 && there.x > p.x + p.day / 2, JSON.stringify([p, there]));
  assert.equal(puts(api).length, 0);
  await page.mouse(["up", p.x + p.day, p.y + 2 * p.hour]);
  await until(page, "button('Rückgängig') && document.body.innerText.includes('Termin verschoben')");
  await settled(page);
  assert.deepEqual(at(api, 5), ["2026-12-25T08:30-09:15"]);
  assert.deepEqual(puts(api).map((b) => [b.times, b.title, b.repeat, b.only]), [[{ allDay: false, start: "2026-12-25T09:30", end: "2026-12-25T10:15", timeZone: "Europe/Berlin" }, undefined, undefined, false]]);
  // Letting go was no click: neither on the event nor on the free time below.
  assert.equal(await ask(page, `!!${panel}`), false);
  await click(page, "Rückgängig");
  await until(page, "document.body.innerText.includes('wieder an seinem alten Platz')");
  assert.deepEqual(at(api, 5), ["2026-12-24T06:30-07:15"]);
});

inBrowser("undo says so when the event is back, and it can be moved again at once", week, wide, async (page, api) => {
  await pull(page, breakfast, 0, 1);
  await until(page, "button('Rückgängig')");
  await settled(page);
  const go = api.slowDown("GET /calendar/events");
  const lists = () => api.asked.filter((a) => a === "GET /calendar/events").length;
  const before = lists();
  await click(page, "Rückgängig");
  while (lists() === before) {
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
  assert.equal(await ask(page, "document.body.innerText.includes('wieder an seinem alten Platz')"), false);
  go();
  await until(page, "document.body.innerText.includes('wieder an seinem alten Platz')");
  await pull(page, breakfast, 0, 2);
  await until(page, "button('Rückgängig')");
  assert.deepEqual(at(api, 5), ["2026-12-24T08:30-09:15"]);
});

inBrowser("the lower edge of an event moves only its end", week, wide, async (page, api) => {
  await pull(page, breakfast, 0, 1, "end");
  await until(page, "button('Rückgängig')");
  assert.deepEqual(at(api, 5), ["2026-12-24T06:30-08:15"]);
  await settled(page);
  await pull(page, breakfast, 0, -3, "end"); // above its beginning, and still in the window
  await until(page, `${event(breakfast)}.getBoundingClientRect().height < 24`);
  await settled(page);
  assert.deepEqual(at(api, 5), ["2026-12-24T06:30-06:45"]);
});

inBrowser("a click, a double click and a hand that shakes change nothing", week, wide, async (page, api) => {
  await until(page, event(breakfast));
  const p = await placeOf(page, breakfast);
  await page.mouse(["down", p.x, p.y], ["move", p.x + 2, p.y + 3], ["up", p.x + 2, p.y + 3]);
  await until(page, `${title} === "Breakfast with Lea"`);
  await page.press("Escape");
  await until(page, `!${panel}`);
  await page.mouse(["down", p.x, p.y], ["up", p.x, p.y], ["down", p.x, p.y], ["up", p.x, p.y]);
  await until(page, `${title} === "Breakfast with Lea"`);
  // Away and back to where it was.
  const again = await placeOf(page, breakfast);
  await page.mouse(["down", again.x, again.y], ["move", again.x, again.y + 90], ["move", again.x, again.y], ["up", again.x, again.y]);
  await settled(page);
  assert.equal(puts(api).length, 0);
});

inBrowser("Escape gives up, and leaves what is open", week, wide, async (page, api) => {
  await openEvent(page, "6:");
  const p = await placeOf(page, breakfast);
  await page.mouse(["down", p.x, p.y], ["move", p.x, p.y + 100]);
  await until(page, "document.querySelector('[data-pending]')");
  await page.press("Escape");
  await settled(page);
  await page.mouse(["up", p.x, p.y]);
  assert.equal(await ask(page, title), "Wrapping presents");
  assert.equal(puts(api).length, 0);
  // The next click counts again.
  await press(page, event(breakfast));
  await until(page, `${title} === "Breakfast with Lea"`);
});

inBrowser("one of a series, all of them, and nothing after all", week, wide, async (page, api) => {
  const before = at(api, 2);
  await pull(page, meetings, 1, 1);
  await until(page, "document.querySelector('dialog[open]')?.innerText.includes('Alle Termine')");
  assert.equal(await ask(page, "document.querySelector('[data-pending]')?.innerText.includes('11:00')"), true);
  await page.press("Escape");
  await settled(page);
  assert.equal(puts(api).length, 0);
  assert.deepEqual(at(api, 2), before);

  await pull(page, meetings, 1, 1);
  await click(page, "Nur diesen Termin");
  await until(page, "button('Rückgängig')");
  await settled(page);
  assert.equal(at(api, 2).filter((x, i) => x !== before[i]).length, 1);
  assert.deepEqual([puts(api)[0].only, puts(api)[0].key, puts(api)[0].repeat], [true, "2026-12-22T09:00:00.000Z", undefined]);
  await click(page, "Rückgängig");
  await until(page, "document.body.innerText.includes('wieder an seinem alten Platz')");
  assert.deepEqual(at(api, 2), before);
  await settled(page);

  await pull(page, meetings, 1, 0);
  await click(page, "Alle Termine");
  await until(page, "document.body.innerText.includes('Termin verschoben')");
  await settled(page);
  const all = puts(api).at(-1);
  // The first one of the series goes one day further, and so does the rule.
  assert.deepEqual([all.only, all.times.start, all.repeat.weekdays], [false, "2026-11-11T10:00", [2]]);
  assert.ok(at(api, 2).includes("2026-12-23T09:00-10:30") && at(api, 2).every((x, i) => x !== before[i]));
  await click(page, "Rückgängig");
  await until(page, "document.body.innerText.includes('wieder an seinem alten Platz')");
  assert.deepEqual(at(api, 2), before);
});

inBrowser("this one and all after it have no way back", week, wide, async (page, api) => {
  await pull(page, meetings, 0, 1);
  await click(page, "Diesen und alle folgenden");
  await until(page, "document.body.innerText.includes('Termin verschoben')");
  assert.equal(await ask(page, "!!button('Rückgängig')"), false);
  assert.deepEqual([puts(api)[0].following, puts(api)[0].times.start], [true, "2026-12-22T11:00"]);
});

inBrowser("the question after pulling can be answered with a key at once", week, wide, async (page, api) => {
  // The browser has much to do, and the page waits for the click of the mouse for longer.
  await page.run("(() => { const { setTimeout } = window; window.setTimeout = (run, ms, ...more) => setTimeout(run, ms || 3000, ...more); })()");
  await pull(page, meetings, 0, 1);
  await until(page, "document.querySelector('dialog[open]')?.contains(document.activeElement)");
  await page.press("Enter");
  await until(page, "!document.querySelector('dialog[open]')");
  await happens(() => puts(api).length === 1);
  assert.equal(puts(api)[0].only, true);
});

inBrowser("participants are asked about, also on the way back", week, wide, async (page, api) => {
  const lunch = api.events.find((e) => e.eventId === 5);
  const person = (addr) => ({ name: "", addr, status: "accepted", optional: false, comment: "", told: "current" });
  Object.assign(lunch, { senderId: 10, organizer: person("robin@example.org"), attendees: [person("robin@example.org"), person("lea@example.org")] });
  await pull(page, breakfast, 1, 0);
  await until(page, "document.querySelector('dialog[open]')?.innerText.includes('lea@example.org')");
  await click(page, "Abbrechen");
  await settled(page);
  assert.deepEqual(at(api, 5), ["2026-12-24T06:30-07:15"]);
  await pull(page, breakfast, 1, 0);
  await click(page, "Speichern und 1 Nachricht senden");
  await until(page, "button('Rückgängig')");
  assert.deepEqual(puts(api).map((b) => b.notify), ["", "", "send"]);
  assert.deepEqual(at(api, 5), ["2026-12-25T06:30-07:15"]);
  await settled(page);
  await click(page, "Rückgängig");
  await click(page, "Speichern, ohne zu senden");
  await until(page, "document.body.innerText.includes('wieder an seinem alten Platz')");
  assert.deepEqual(at(api, 5), ["2026-12-24T06:30-07:15"]);
});

inBrowser("someone else has changed the event meanwhile", week, wide, async (page, api) => {
  await until(page, event(breakfast));
  await quiet(api); // it loads everything again when it is connected, and would know
  const theirs = api.events.find((e) => e.eventId === 5);
  Object.assign(theirs, { etag: "7", start: "2026-12-24T06:45:00.000Z", times: { ...theirs.times, start: "2026-12-24T07:45" } }); // and nobody has said so
  await pull(page, breakfast, 1, 0);
  await until(page, "document.body.innerText.includes('Nicht verschoben. Der Termin wurde inzwischen geändert.')");
  assert.equal(puts(api).length, 0);
  await settled(page);
  await pull(page, breakfast, 1, 0);
  await until(page, "button('Rückgängig')");
  await settled(page);
  theirs.etag = "20";
  await click(page, "Rückgängig");
  await until(page, "document.body.innerText.includes('Nicht zurückverschoben.')");
  assert.deepEqual(at(api, 5), ["2026-12-25T06:45-07:15"]);
});

inBrowser("what cannot be moved: read-only calendars, and what others organize", week, wide, async (page, api) => {
  for (const key of [grandma, "4:", "821:2026-12-24T13:00:00Z", "802:"]) {
    await until(page, event(key));
    await ask(page, `${event(key)}.scrollIntoView({ block: "center" })`);
    const p = await placeOf(page, key);
    await page.mouse(["down", p.x, p.y], ["move", p.x - 60, p.y + 60]);
    await until(page, "document.querySelector('.cursor-not-allowed')");
    assert.equal(await ask(page, "!!document.querySelector('[data-pending]')"), false, key);
    await page.mouse(["up", p.x - 60, p.y + 60]);
    await until(page, "!document.querySelector('.cursor-not-allowed')");
    assert.equal(await ask(page, `!!${panel}`), false, key);
    assert.equal(await ask(page, `!!${event(key)}.querySelector("[data-edge]")`), false, key);
  }
  assert.equal(puts(api).length, 0);
}, { sharedCalendars: true });

inBrowser("the hours scroll along near the edge", week, { width: 1440, height: 600 }, async (page, api) => {
  await until(page, event(breakfast));
  const p = await placeOf(page, breakfast);
  await page.mouse(["down", p.x, p.y], ["move", p.x, p.y + 60], ["move", p.x, 596]);
  await until(page, `(() => { const s = document.querySelector("[data-view] > div"); return s.scrollTop + s.clientHeight >= s.scrollHeight - 1; })()`);
  await page.mouse(["up", p.x, 596]);
  await until(page, "button('Rückgängig')");
  const [start] = at(api, 5);
  assert.ok(start > "2026-12-24T21:00" && start < "2026-12-24T23:00", start);
});

inBrowser("in the month, an event goes to another day and keeps its time", "/calendar/month/2026-12-24", wide, async (page, api) => {
  await until(page, event(breakfast));
  const cell = (day) => ask(page, `(() => { const r = [...document.querySelectorAll("[data-view] button")].find((b) => b.ariaLabel?.includes("${day}")).getBoundingClientRect(); return [r.x + r.width / 2, r.y + 50]; })()`);
  const p = await placeOf(page, breakfast);
  const [x, y] = await cell("16. Dezember 2026");
  await page.mouse(["down", p.x, p.y], ["move", p.x - 20, p.y], ["move", x, y]);
  await until(page, "document.querySelector('[data-pending]')");
  await page.mouse(["up", x, y]);
  await until(page, "button('Rückgängig')");
  await settled(page);
  assert.deepEqual(at(api, 5), ["2026-12-16T06:30-07:15"]);
  assert.equal(await ask(page, `!!${panel}`), false);
});

/** Where a time is on the page, in a column of the week or the day. It has to be in view. */
const spotAt = (page, column, hours) => ask(page, `(() => {
  const r = document.querySelectorAll("[data-view] .relative.border-l")[${column}].getBoundingClientRect();
  return [r.x + r.width - 8, r.y + ${hours * 48}];
})()`);
const drawn = "document.querySelector('[data-event=\"0:new\"]')";
/** What the form says: from when to when. */
const times = (page) => ask(page, `[...${panel}.querySelectorAll("input[type=date], input[type=time]")].map((i) => i.value).join(" ")`);
const formOpen = (page) => until(page, `${panel}?.querySelector("form input[type=date]")`);

inBrowser("pulling over free time opens the form with these times, up as well as down", week, wide, async (page, api) => {
  await until(page, event(breakfast));
  const [x, from] = await spotAt(page, 4, 14.05);
  const [, to] = await spotAt(page, 4, 15.8);
  await page.mouse(["down", x, from], ["move", x, from + 8], ["move", x, to]);
  await until(page, `${time(`${drawn}?.innerText`)} === "14:00–16:00" && document.querySelector(".cursor-crosshair")`);
  assert.equal(await ask(page, `!!${panel}`), false);
  await page.mouse(["up", x, to]);
  await formOpen(page);
  assert.equal(await times(page), "2026-12-25 14:00 2026-12-25 16:00");
  assert.equal(await ask(page, `!!${drawn}`), false);

  // Again, while the form is open: its own time goes. From below, over midnight, and across an event.
  const [x2, low] = await spotAt(page, 4, 9.1);
  const [x1, high] = await spotAt(page, 3, 12.1);
  await page.mouse(["down", x2, low], ["move", x2, low - 9], ["move", x1, high]);
  await until(page, `${drawn}`);
  await page.mouse(["up", x1, high]);
  await until(page, `${panel}.querySelector("input[type=time]").value === "12:00"`);
  assert.equal(await times(page), "2026-12-24 12:00 2026-12-25 09:15");
  // Giving up leaves nothing behind.
  await click(page, "Abbrechen");
  await until(page, `!${panel} && !${drawn}`);
  assert.equal(api.asked.some((a) => a.startsWith("POST /calendar/events")), false);
});

inBrowser("Escape gives up a new event, and a click makes one of the usual length", week, wide, async (page) => {
  await until(page, event(breakfast));
  const [x, y] = await spotAt(page, 4, 14.05);
  await page.mouse(["down", x, y], ["move", x, y + 60]);
  await until(page, drawn);
  await page.press("Escape");
  await until(page, `!${drawn} && !document.querySelector(".cursor-crosshair")`);
  await page.mouse(["up", x, y + 60]);
  assert.equal(await ask(page, `!!${panel}`), false);
  await page.mouse(["move", x, y], ["down", x, y], ["up", x, y]);
  await formOpen(page);
  assert.equal(await times(page), "2026-12-25 14:00 2026-12-25 15:00");
});

inBrowser("in the month, pulling over days makes an event of whole days", "/calendar/month/2026-12-24", wide, async (page) => {
  await until(page, event(breakfast));
  const cell = (day) => ask(page, `(() => { const r = [...document.querySelectorAll("[data-view] button")].find((b) => b.ariaLabel?.includes("${day}")).getBoundingClientRect(); return [r.x + r.width / 2, r.y + 95]; })()`);
  const [x, y] = await cell("18. Dezember 2026");
  const [x2, y2] = await cell("15. Dezember 2026");
  await page.mouse(["down", x, y], ["move", x - 20, y], ["move", x2, y2]);
  await until(page, `${drawn}?.innerText === "Neuer Termin"`);
  await page.mouse(["up", x2, y2]);
  await formOpen(page);
  assert.equal(await times(page), "2026-12-15 2026-12-18");
});

inBrowser("without a calendar to write into, there is nothing to pull", week, wide, async (page) => {
  await until(page, event(breakfast));
  const [x, y] = await spotAt(page, 4, 14.05);
  await page.mouse(["down", x, y], ["move", x, y + 60]);
  assert.equal(await ask(page, `!!${drawn} || !!document.querySelector(".cursor-crosshair")`), false);
  await page.mouse(["up", x, y + 60]);
  assert.equal(await ask(page, `!!${panel}`), false);
}, { onlyCalendarsToRead: true });

const pushes = `{
  const push = history.pushState;
  window.pushed = [];
  history.pushState = function (state, title, path) { pushed.push(path); push.call(this, state, title, path); };
}`;
const lifted = "document.querySelector('[data-lifted] [data-pending]')";
const calm = (page) => until(page, "!document.querySelector('[data-pending], [data-lifted], [data-target]')");
/** Holds a finger on an event until it is lifted. It says where. */
const lift = async (page, key) => {
  await until(page, event(key));
  await ask(page, `${event(key)}.scrollIntoView({ block: "center" })`);
  const p = await placeOf(page, key);
  await page.fingers([[p.x, p.y]]);
  await until(page, lifted);
  return p;
};
const scrolled = (page) => ask(page, "document.querySelector('[data-view] > div').scrollTop");

inBrowser("an event that a finger holds goes to another day and time, and back", week, { ...phone, before: pushes }, async (page, api) => {
  const p = await lift(page, breakfast);
  const top = await scrolled(page);
  assert.equal(await ask(page, time("document.querySelector('[data-target]').innerText")), "Do. 24. Dez., 07:30–08:15");
  // Over the next day and further: the element where the touch began is gone by then.
  await page.fingers([[p.x + 20, p.y + 20]], [[p.x + p.day, p.y + p.hour]]);
  await until(page, `${time("document.querySelector('[data-target]')?.innerText")} === "Fr. 25. Dez., 08:30–09:15"`);
  await page.fingers([[p.x + p.day, p.y + 1.5 * p.hour]], [[p.x + p.day, p.y + 2 * p.hour]]);
  await until(page, `${time("document.querySelector('[data-target]')?.innerText")} === "Fr. 25. Dez., 09:30–10:15"`);
  assert.equal(await scrolled(page), top);
  assert.equal(puts(api).length, 0);
  await page.fingers([]);
  await until(page, "button('Rückgängig')");
  await calm(page);
  assert.deepEqual(at(api, 5), ["2026-12-25T08:30-09:15"]);
  // It was no swipe, and no tap either.
  assert.deepEqual([await page.run("pushed.length"), await ask(page, `!!${panel}`)], [0, false]);
  await click(page, "Rückgängig");
  await until(page, "document.body.innerText.includes('wieder an seinem alten Platz')");
  assert.deepEqual(at(api, 5), ["2026-12-24T06:30-07:15"]);
});

inBrowser("a finger that stays on free time pulls a new event, and one that does not scrolls", "/calendar/day/2026-12-25", { ...phone, before: pushes }, async (page) => {
  await until(page, "document.querySelector('[data-view] > div').scrollTop > 0 && document.querySelector('[data-floating]') && document.querySelector('[data-view]').innerText.includes('Christmas')"); // which moves the hours down
  const [x, y] = await spotAt(page, 0, 11.1);
  await page.fingers([[x, y]]);
  await until(page, `${drawn} && ${time("document.querySelector('[data-target]')?.innerText")} === "Fr. 25. Dez., 11:00–12:00"`);
  const top = await scrolled(page);
  await page.fingers([[x - 40, y + 60]], [[x - 90, y + 2.5 * 48]]);
  await until(page, `${time("document.querySelector('[data-target]')?.innerText")} === "Fr. 25. Dez., 11:00–13:45"`);
  assert.equal(await scrolled(page), top);
  await page.fingers([]);
  await formOpen(page);
  assert.equal(await times(page), "2026-12-25 11:00 2026-12-25 13:45");
  await page.run("history.back()");
  await until(page, `!${panel} && document.querySelector("[data-floating]")`);

  // Only staying there is as good as a click.
  const [x1, y1] = await spotAt(page, 0, 11.1);
  await page.fingers([[x1, y1]]);
  await until(page, drawn);
  await page.fingers([]);
  await formOpen(page);
  assert.equal(await times(page), "2026-12-25 11:00 2026-12-25 12:00");
  await page.run("history.back()");
  await until(page, `!${panel} && document.querySelector("[data-floating]")`);

  const before = await scrolled(page);
  const [x2, y2] = await spotAt(page, 0, 14);
  await page.swipe([x2, y2], [x2, y2 - 120]);
  await until(page, `document.querySelector('[data-view] > div').scrollTop > ${before}`);
  assert.equal(await ask(page, `!!${drawn} || !!${panel}`), false);
});

inBrowser("on phones, a finger that stays pulls over the days of the month", "/calendar/month/2026-12-24", phone, async (page) => {
  await until(page, "document.querySelectorAll('[data-view] button').length > 40 && document.querySelector('[data-floating]')");
  const cell = (day) => ask(page, `(() => { const r = [...document.querySelectorAll("[data-view] button")].find((b) => b.ariaLabel?.includes("${day}")).getBoundingClientRect(); return [r.x + r.width / 2, r.y + r.height + 40]; })()`);
  const [x, y] = await cell(" 1. Dezember 2026");
  const [x2] = await cell(" 3. Dezember 2026");
  await page.fingers([[x, y]]);
  await until(page, drawn);
  await page.fingers([[x + 20, y]], [[x2, y]], []);
  await formOpen(page);
  assert.equal(await times(page), "2026-12-01 2026-12-03");
});

inBrowser("sideways within the same day, a finger that holds an event does not swipe", "/calendar/day/2026-12-24", { ...phone, before: pushes }, async (page, api) => {
  const p = await lift(page, breakfast);
  await page.fingers([[p.x - 50, p.y]], [[p.x - 140, p.y + 4]], []);
  await calm(page);
  assert.deepEqual([await page.run("pushed.length"), puts(api).length, await ask(page, `!!${panel}`)], [0, 0, false]);
});

inBrowser("a finger that does not stay scrolls, and a tap opens, also a slow one", "/calendar/day/2026-12-24", phone, async (page, api) => {
  await until(page, event(breakfast));
  const p = await placeOf(page, breakfast);
  const top = await scrolled(page);
  await page.swipe([p.x, p.y + 60], [p.x, p.y - 60]);
  await until(page, `document.querySelector('[data-view] > div').scrollTop > ${top}`);
  assert.equal(await ask(page, `!!${lifted}`), false);
  // It rolls on for a while, and a finger would only stop it.
  await page.run(`new Promise((resolve) => {
    const s = document.querySelector("[data-view] > div");
    let [last, same] = [-1, 0];
    const look = () => {
      same = s.scrollTop === last ? same + 1 : 0;
      last = s.scrollTop;
      return same > 10 ? resolve() : requestAnimationFrame(look);
    };
    look();
  })`);
  // The quick one first: right after another tap at the same place, it would be a double click.
  await ask(page, `${event(breakfast)}.scrollIntoView({ block: "center" })`);
  const again = await placeOf(page, breakfast);
  await page.fingers([[again.x, again.y]], []);
  await until(page, `${title} === "Breakfast with Lea"`);
  await page.run("history.back()");
  await until(page, `!${panel}`);
  await lift(page, breakfast);
  await page.fingers([]);
  await until(page, `${title} === "Breakfast with Lea"`);
  assert.equal(puts(api).length, 0);
});

inBrowser("a second finger gives up, and so does the way back", week, phone, async (page, api) => {
  let p = await lift(page, breakfast);
  await page.fingers([[p.x, p.y + 90]]);
  await until(page, "document.querySelector('[data-target]')?.innerText.includes('09:')");
  await page.fingers([[p.x, p.y + 90], [p.x + 80, p.y + 200]]);
  await calm(page);
  await page.fingers([[p.x, p.y + 120], [p.x + 80, p.y + 200]], []);
  p = await lift(page, breakfast);
  await page.fingers([[p.x, p.y + 90]], [[p.x, p.y]], []);
  await calm(page);
  assert.deepEqual([puts(api).length, await ask(page, `!!${panel}`)], [0, false]);
  assert.deepEqual(at(api, 5), ["2026-12-24T06:30-07:15"]);
});

inBrowser("what cannot be moved is not lifted", week, phone, async (page, api) => {
  await until(page, event(grandma));
  await ask(page, `${event(grandma)}.scrollIntoView({ block: "center" })`);
  const p = await placeOf(page, grandma);
  await page.fingers([[p.x, p.y]]);
  await new Promise((resolve) => setTimeout(resolve, 700)); // longer than it takes to lift one
  assert.equal(await ask(page, `!!${lifted}`), false);
  await page.fingers([]);
  assert.equal(puts(api).length, 0);
});

inBrowser("a finger asks the same about a series", "/calendar/week/2026-12-22", phone, async (page, api) => {
  const before = at(api, 2);
  const p = await lift(page, meetings);
  await page.fingers([[p.x, p.y + 20]], [[p.x, p.y + p.hour]], []);
  await click(page, "Nur diesen Termin");
  await until(page, "button('Rückgängig')");
  await calm(page);
  assert.equal(at(api, 2).filter((x, i) => x !== before[i]).length, 1);
});

for (const [name, size] of Object.entries({ phone, tablet: { width: 1024, height: 768 } })) {
  inBrowser(`in the month, a finger takes an event to another day: ${name}`, "/calendar/month/2026-12-24", size, async (page, api) => {
    const p = await lift(page, breakfast);
    const [x, y] = await ask(page, `(() => { const r = [...document.querySelectorAll("[data-view] button")].find((b) => b.ariaLabel?.includes("16. Dezember 2026")).getBoundingClientRect(); return [r.x + r.width / 2, r.y + 40]; })()`);
    await page.fingers([[p.x - 20, p.y]], [[x, y]]);
    await until(page, `${time("document.querySelector('[data-target]')?.innerText")}.startsWith("Mi. 16. Dez.")`);
    await page.fingers([]);
    await until(page, "button('Rückgängig')");
    await calm(page);
    assert.deepEqual(at(api, 5), ["2026-12-16T06:30-07:15"]);
  }, { events: [5] });
}

inBrowser("on a tablet, the lower edge moves all of the event", week, { width: 1024, height: 768 }, async (page, api) => {
  await until(page, event(breakfast));
  const p = await placeOf(page, breakfast);
  await page.fingers([[p.x, p.end]]);
  await until(page, lifted);
  await page.fingers([[p.x, p.end + 20]], [[p.x, p.end + p.hour]], []);
  await until(page, "button('Rückgängig')");
  await calm(page);
  assert.deepEqual(at(api, 5), ["2026-12-24T07:30-08:15"]);
});

inBrowser("the hours scroll along under a finger", "/calendar/day/2026-12-24", phone, async (page, api) => {
  const p = await lift(page, breakfast);
  const bottom = await ask(page, "document.querySelector('[data-view] > div').getBoundingClientRect().bottom");
  await page.fingers([[p.x, p.y + 60]], [[p.x, bottom - 6]]);
  await until(page, `(() => { const s = document.querySelector("[data-view] > div"); return s.scrollTop + s.clientHeight >= s.scrollHeight - 1; })()`);
  await page.fingers([]);
  await until(page, "button('Rückgängig')");
  assert.ok(at(api, 5)[0] > "2026-12-24T19:00", at(api, 5)[0]);
});

inBrowser("answering an invitation", week, wide, async (page, api) => {
  await openEvent(page, grandma);
  assert.ok(await ask(page, `${panel}.innerText.includes("Lea Bennett") && ${panel}.innerText.includes("vielleicht")`));
  await click(page, "Zusagen");
  await until(page, `button("✓ Zusagen")?.ariaPressed === "true"`);
  assert.equal(api.events.find((e) => e.eventId === 1).mine.status, "accepted");
});

inBrowser("the form asks before it throws something away", "/calendar", phone, async (page) => {
  await loaded(page);
  await press(page, "all('[data-floating]')[0]");
  await until(page, `heading() === "Neuer Termin" && document.activeElement.maxLength === 250`);
  await page.type("Halb fertig");
  await click(page, "Zurück zum Kalender");
  await until(page, "document.querySelector('dialog[open]')?.innerText.includes('verwerfen')");
  await click(page, "Verwerfen");
  await until(page, `!${panel} && visible(document.querySelector('[data-view]'))`);
  // Whatever else leads away, the input can be brought back.
  await press(page, "all('[data-floating]')[0]");
  await until(page, "document.activeElement.maxLength === 250");
  await page.type("Noch da");
  await page.run("history.back()");
  await click(page, "Weiter bearbeiten");
  await until(page, `${panel}?.querySelector("input").value === "Noch da"`);
});

inBrowser("events of read-only calendars can be opened, but not changed", week, wide, async (page) => {
  await openEvent(page, "3:");
  assert.deepEqual(await ask(page, `[${title}, !!button("Termin ändern"), !!button("Löschen"), !!${panel}.querySelector("[aria-label='nur lesen']")]`), ["Christmas", false, false, true]);
  // Its dialog says why.
  await click(page, "Kalender Holidays ändern");
  await until(page, "document.querySelector('dialog[open]')?.innerText.includes('lässt dich diesen Kalender nicht ändern')");
});

inBrowser("a login that no longer works", week, wide, async (page) => {
  await loaded(page); // what was loaded before still shows
  await until(page, "document.querySelector('main').innerText.includes('Der Server hat die Anmeldung abgelehnt.')");
  await click(page, "Einstellungen öffnen");
  await until(page, "location.pathname === '/settings/accounts/90' && heading() === 'Scrinium bearbeiten'");
}, { calendarStopped: true });

inBrowser("without a login, the calendar only says so", "/calendar", wide, async (page) => {
  await until(page, "button('Einstellungen öffnen')");
  assert.deepEqual(await ask(page, `[heading(), !!${small}, !!button("Neuer Termin")]`), ["Kalender", false, false]);
}, { login: false });

inBrowser("a finger leads through the days on a phone", week, { ...phone, before: pushes }, async (page) => {
  await loaded(page);
  await page.swipe([300, 600], [90, 610]);
  await until(page, "location.pathname === '/calendar/week/2026-12-27'");
  await page.swipe([90, 600], [300, 590]);
  await until(page, `location.pathname === "${week}"`);
  await page.press("d");
  await until(page, "location.pathname === '/calendar/day/2026-12-24'");
  await page.swipe([300, 600], [90, 600]);
  await until(page, "location.pathname === '/calendar/day/2026-12-25'");
  // Up and down scrolls, and the list has its buttons.
  await page.swipe([200, 700], [180, 400]);
  await page.press("l");
  await until(page, "location.pathname === '/calendar/list/2026-12-25'");
  await page.swipe([300, 600], [90, 600]);
  await click(page, "Nächste 30 Tage");
  await until(page, "location.pathname === '/calendar/list/2027-01-24'");
  await page.press("d");
  await until(page, "location.pathname === '/calendar/day/2027-01-24'");
  // Each finger was one step, and the browser did not go back as well.
  const steps = ["week/2026-12-27", "week/2026-12-24", "day/2026-12-24", "day/2026-12-25", "list/2026-12-25", "list/2027-01-24", "day/2027-01-24"];
  assert.deepEqual(await page.run("pushed"), steps.map((s) => `/calendar/${s}`));
  assert.equal(await page.run("history.length"), steps.length + 2); // with the first page, and an empty one before it
  // At the edge, going back is up to the browser: the calendar neither moves nor keeps it from
  // that. Without a real finger, because the browser would go back whenever it gets to it.
  const drag = (from, to) => page.run(`(() => {
    const surface = document.querySelector("[data-view]");
    const send = (type, x, ended) => {
      const touch = { identifier: 1, target: surface, clientX: x, clientY: 600 };
      // Not every browser lets a page make a TouchEvent.
      const event = Object.assign(new Event(type, { bubbles: true, cancelable: true }), { touches: ended ? [] : [touch], changedTouches: [touch] });
      surface.dispatchEvent(event);
      return event.defaultPrevented;
    };
    send("touchstart", ${from});
    const kept = send("touchmove", ${to});
    send("touchend", ${to}, true);
    return [kept, pushed.length];
  })()`);
  assert.deepEqual(await drag(4, 250), [false, steps.length]);
  assert.deepEqual(await drag(386, 150), [false, steps.length]);
  assert.deepEqual(await drag(60, 250), [true, steps.length + 1]);
});

inBrowser("a new event on a phone is on the day in view", "/calendar/day/2027-01-15", phone, async (page) => {
  await until(page, "all('[data-floating]').length === 1");
  await press(page, "all('[data-floating]')[0]");
  await until(page, `${panel}?.querySelector("input[type=date]")?.value === "2027-01-15"`);
});

inBrowser("the date field and the chips on a phone", "/calendar", phone, async (page) => {
  await loaded(page);
  await ask(page, `(() => {
    const field = all("input[type=date]")[0];
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(field, "2027-03-14");
    field.dispatchEvent(new Event("input", { bubbles: true }));
  })()`);
  await until(page, "location.pathname === '/calendar/list/2027-03-14'");
  await click(page, "Tag");
  await until(page, "location.pathname === '/calendar/day/2027-03-14' && button('Tag').ariaPressed === 'true'");
  await click(page, "Heute");
  await until(page, "location.pathname === '/calendar/day/2026-12-24'");
});

// There is no keyboard in a test, so the page is told that one covers it, as in Safari.
const keyboard = `{
  const view = Object.assign(new EventTarget(), { height: 0, offsetTop: 0, scale: 1, width: 390 });
  Object.defineProperty(window, "visualViewport", { value: view });
  addEventListener("DOMContentLoaded", () => { view.height = innerHeight; });
  window.keyboard = (high, up = 0) => { view.height = innerHeight - high; view.offsetTop = up; view.dispatchEvent(new Event("resize")); };
}`;
inBrowser("the buttons of the form stay above the keyboard", "/calendar/day/2026-12-24", { ...phone, before: keyboard }, async (page) => {
  await loaded(page);
  await press(page, "all('[data-floating]')[0]");
  await until(page, "document.activeElement.maxLength === 250");
  const bottom = "Math.round(all('[data-buttons]')[0].getBoundingClientRect().bottom)";
  assert.equal(await ask(page, bottom), 844);
  await page.run("keyboard(320)");
  await until(page, `${bottom} === 524`);
  await page.run("keyboard(320, 100)"); // Safari has moved the page up
  await until(page, `${bottom} === 624`);
  // What is being typed can be seen.
  assert.ok(await ask(page, "document.activeElement.getBoundingClientRect().bottom < 524"));
  await page.run("keyboard(0)");
  await until(page, `${bottom} === 844`);
});

for (const [name, size, least] of [["computers", wide, 44], ["phones", phone, 48]]) {
  inBrowser(`every target of the calendar is large enough on ${name}`, "/calendar/week/2026-12-24", size, async (page) => {
    await loaded(page);
    // Events are as high as they are long, and the days of a month share the room there is.
    const exempt = "[data-event], [data-view=month] button, [data-day]";
    const check = tooSmall(least).replace('all("button, a[href], select")', `all("button, a[href], select, input:not([type=checkbox])").filter((b) => !b.matches("${exempt}"))`);
    assert.deepEqual(await ask(page, check), [], "week");
    await page.press("l");
    await until(page, "document.querySelector('[data-view=list] [data-event]')");
    assert.deepEqual(await ask(page, check.replace("[data-event], ", "")), [], "list");
    await openEvent(page, grandma);
    // The link in the description is in a sentence.
    const wanted = check.replace("a[href], ", "");
    assert.deepEqual(await ask(page, wanted), [], "event");
    await ask(page, "[...document.querySelectorAll('[data-panel] button')].at(-1).scrollIntoView({ block: 'center' })");
    assert.deepEqual(await ask(page, wanted), [], "answer");
    await click(page, least === 48 ? "Zurück zum Kalender" : "Schließen");
    await until(page, `!${panel}`);
    await page.press("c");
    await until(page, `${panel}?.querySelector("form")`);
    assert.deepEqual(await ask(page, wanted), [], "form");
    await ask(page, "[...document.querySelectorAll('[data-panel] textarea')].at(-1).scrollIntoView({ block: 'end' })");
    assert.deepEqual(await ask(page, wanted), [], "form below");
  });
}
});

const today = "document.querySelector('[data-today]')";
const rows = `[...${today}.querySelectorAll('[data-event]')].map((b) => b.innerText.replace(/\\n/g, " | ") + (b.dataset.over ? " (over)" : ""))`;
const huge = { width: 1600 };

describe("today's events next to the mail", { concurrency: 4 }, () => {
inBrowser("in the order of the day, and a click opens one in the calendar", "/all/inbox/1/m/1001", huge, async (page) => {
  await until(page, `${today}?.querySelector("[data-event]")`);
  assert.deepEqual(await ask(page, rows), ["Christmas Eve | Ganztägig", "Breakfast with Lea | 07:30 · Corner Café (over)", "Wrapping presents | 08:45", "Christmas with Grandma | 17:00 · 4 Linden Street, Springfield"]);
  assert.equal(await ask(page, `${today}.querySelector("h2").innerText`), "Donnerstag, 24. Dezember");
  assert.equal(await ask(page, `Math.round(${today}.getBoundingClientRect().width)`), 280);
  assert.ok(await ask(page, `${today}.getBoundingClientRect().left >= document.querySelector("main").getBoundingClientRect().right - 1`));
  assert.equal(await ask(page, "[all('main').length, all('h1').length, document.documentElement.scrollWidth <= innerWidth].join()"), "1,1,true");
  await ask(page, `${today}.querySelector('[data-event="${grandma}"]').click()`);
  await until(page, `location.pathname === "${week}" && ${title} === "Christmas with Grandma"`);
  await page.run("history.back()");
  await until(page, `location.pathname === "/all/inbox/1/m/1001" && heading() === "Christmas with Grandma: who is bringing what?" && ${today}`);
});

inBrowser("only from 1600 px on, and only next to a message", "/", huge, async (page) => {
  await until(page, "document.querySelector('[data-list] li[data-message]')");
  assert.equal(await ask(page, `!!${today}`), false);
  await ask(page, "document.querySelector('li[data-message=\"1002\"] button').click()");
  await until(page, today);
  await page.resize({ width: 1599 });
  await until(page, `!${today}`);
  await page.resize(huge);
  await until(page, `${today} && button("Antworten") && !button("Antworten").disabled`);
  await page.press("r");
  // They stay next to the answer, so that nothing moves.
  await until(page, `location.pathname.startsWith("/compose/") && document.activeElement.matches("textarea") && ${today}`);
});

inBrowser("nothing left: the first event of tomorrow", "/m/1001", huge, async (page) => {
  await until(page, `${today}?.querySelector("section")`);
  assert.deepEqual(await ask(page, rows), ["Breakfast with Lea | 07:30 · Corner Café (over)", "Christmas | Tag 1 von 2"]);
  const text = await ask(page, `${today}.innerText.replace(/\\s+/g, " ")`);
  assert.match(text, /Heute steht nichts mehr an\. Morgen Christmas/);
}, { events: [5, 3] });

inBrowser("nothing today and nothing tomorrow", "/m/1001", huge, async (page) => {
  await until(page, `${today}?.innerText.includes("Heute steht nichts mehr an.")`);
  assert.equal(await ask(page, `${today}.innerText.includes("Morgen")`), false);
}, { events: [2] });

inBrowser("without the events of hidden calendars", "/m/1001", huge, async (page, api) => {
  await until(page, `${today}?.querySelector("[data-event]")`);
  assert.deepEqual(await ask(page, rows), ["Christmas Eve | Ganztägig"]);
  // Another window has shown the calendar again.
  api.calendars[0].hidden = false;
  api.publish("calendar.changed", {});
  await until(page, `${today}.querySelectorAll("[data-event]").length === 4`);
}, { hiddenCalendars: [1] });

inBrowser("without a login there is no column, and no offer of one", "/m/1001", { ...huge, before: "try { localStorage.setItem('scrinium.hideToday', '1'); } catch {}" }, async (page) => {
  await until(page, "document.body.innerText.includes('Hi everyone')");
  await click(page, "Mehr");
  await until(page, "document.querySelector('[role=menu]')?.innerText.includes('Drucken')");
  assert.deepEqual(await ask(page, `[!!${today}, document.querySelector("[role=menu]").innerText.includes("Heutige Termine")]`), [false, false]);
}, { login: false });

inBrowser("at midnight, while the page is open", "/m/1001", { ...huge, before: ownClock }, async (page) => {
  await until(page, `${today}?.querySelector("[data-event]")`);
  await page.run("goTo('2026-12-24T19:59:30Z')");
  await until(page, `${rows}.filter((r) => r.endsWith("(over)")).length === 2 && !${today}.innerText.includes("Morgen")`);
  await page.run("goTo('2026-12-24T22:59:50Z')");
  assert.equal(await ask(page, `${today}.querySelector("h2").innerText`), "Donnerstag, 24. Dezember");
  await page.run("goTo('2026-12-24T23:00:30Z')");
  await until(page, `${today}.querySelector("h2").innerText === "Freitag, 25. Dezember" && ${rows}.join() === "Christmas | Tag 1 von 2"`);
});

inBrowser("after the computer slept", "/m/1001", { ...huge, before: ownClock }, async (page) => {
  await until(page, `${today}?.querySelector("[data-event]")`);
  await page.run("sleepUntil('2026-12-26T08:00:00Z')");
  await page.run("dispatchEvent(new Event('focus'))");
  await until(page, `${today}.querySelector("h2").innerText === "Samstag, 26. Dezember" && ${rows}.join() === "Christmas | Tag 2 von 2,Lunch with Tom | 12:00 · 12 Garden Lane"`);
});

const hide = async (page) => {
  await until(page, today);
  await click(page, "Heutige Termine ausblenden");
  await until(page, `!${today}`);
};
const showAgain = async (page) => {
  await until(page, "document.body.innerText.includes('Hi everyone')");
  await click(page, "Mehr");
  await until(page, "document.querySelector('[role=menu]')?.innerText.includes('Heutige Termine zeigen')");
  await ask(page, "[...document.querySelectorAll('[role=menuitem]')].find((i) => i.innerText.includes('Heutige Termine zeigen')).click()");
  await until(page, today);
};
inBrowser("hidden, it stays so after a reload, until the menu brings it back", "/m/1001", huge, async (page) => {
  await hide(page);
  await page.reload();
  await until(page, "document.body.innerText.includes('Hi everyone')");
  await until(page, "document.querySelector('[data-open]')");
  assert.equal(await ask(page, `!!${today}`), false);
  await showAgain(page);
  await page.reload();
  await until(page, today);
  // Nobody finds it hidden who logs in after someone else.
  await hide(page);
  await click(page, "Menü");
  await click(page, "robin abmelden");
  await until(page, "document.querySelector('input[type=password]') && localStorage.getItem('scrinium.hideToday') === null");
});

inBrowser("hidden without storage, as in some private windows", "/m/1001", { ...huge, before: "Object.defineProperty(window, 'localStorage', { get() { throw new Error('forbidden'); } });" }, async (page) => {
  await hide(page);
  // It lasts as long as the page, also on other pages.
  await click(page, "Kalender");
  await until(page, "location.pathname.startsWith('/calendar/')");
  await page.run("history.back()");
  await until(page, "document.body.innerText.includes('Hi everyone')");
  assert.equal(await ask(page, `!!${today}`), false);
  await showAgain(page);
});

inBrowser("titles from anywhere are text, and long ones are cut", "/m/1001", huge, async (page, api) => {
  await until(page, `${today}?.querySelector("[data-event]")`);
  Object.assign(api.events.find((e) => e.eventId === 6), { title: "<img src=x onerror='window.hacked = 1'>", location: "<b>hier</b>" });
  api.publish("calendar.changed", {});
  await until(page, `${rows}.some((r) => r.startsWith("<img src=x") && r.endsWith("<b>hier</b>"))`);
  assert.deepEqual(await ask(page, `[${today}.querySelector("img, b"), window.hacked ?? null]`), [null, null]);
  assert.ok(await ask(page, `${today}.scrollWidth <= ${today}.clientWidth + 1`));
  assert.ok(await ask(page, `${today}.querySelector('[data-event="${grandma}"]').getBoundingClientRect().height < 80`));
  assert.deepEqual(await ask(page, tooSmall(44).replace('all("button, a[href], select")', '[...document.querySelectorAll("[data-today] button")]')), []);
}, { long: true });
});
