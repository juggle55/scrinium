// The pages of the tasks. screens.test.mjs runs them, in the same process.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, drawer, happens, inBrowser, phone, press, quiet, time, tooSmall, until, wide } from "../browser.mjs";
import { field, fill, panel, pick } from "../panel.mjs";

const rows = "all('[data-task]').length > 0";
const titles = "all('[data-task]').map((li) => li.querySelector('button:last-of-type > span').innerText)";
const row = (id) => `document.querySelector('[data-task="${id}"]')`;
const box = (id) => `${row(id)}.querySelector('[role=checkbox]')`;
const loaded = (page) => until(page, `${panel}?.querySelector("form")`);
const notice = "(document.querySelector('body [role=status].fixed')?.innerText ?? '')";
const headings = "all('[data-tasks] h2').map((h) => h.innerText)";
/** What the browser has sent, without the path. */
const sent = (api, start) => api.asked.filter((a) => a.startsWith(`${start} {`)).map((a) => JSON.parse(a.slice(start.length + 1)));
/** Loads another page. */
const go = async (page, path) => page.goto(`${await page.run("location.origin")}${path}`);
const T = { tasks: true };

describe("the pages of the tasks", { concurrency: 4 }, () => {
for (const [width, want] of Object.entries({
  390: { rail: false, column: false, bottom: true, menu: true, list: true, floating: true, panel: false },
  768: { rail: true, column: false, bottom: false, menu: true, list: true, floating: false, panel: false },
  1024: { rail: true, column: false, bottom: false, menu: true, list: true, floating: false, panel: false },
  1280: { rail: true, column: true, bottom: false, menu: false, list: true, floating: false, panel: false },
  1440: { rail: true, column: true, bottom: false, menu: false, list: true, floating: false, panel: false },
})) {
  const see = `({
    rail: !!rail(), column: all("nav").some((n) => n.getAttribute("aria-label") === "Listen"), bottom: all("nav").some((n) => n.getAttribute("aria-label") === "Seiten"),
    menu: all("[data-menu]").length === 1, list: all("[data-tasks]").length === 1, floating: all("[data-floating]").length === 1, panel: all("[data-panel]").length === 1,
  })`;
  const fits = "document.documentElement.scrollWidth <= innerWidth";
  const onPhone = width === "390";
  const besides = Number(width) >= 1024;
  inBrowser(`what shows where at ${width} px`, "/tasks/today", { width: Number(width), height: 844 }, async (page) => {
    await until(page, rows);
    assert.deepEqual(await ask(page, see), want);
    assert.equal(await ask(page, "heading()"), "Heute");
    assert.ok(await ask(page, fits));
    assert.ok(await ask(page, "!!button('Neue Aufgabe')"));
    await ask(page, `${row(2)}.querySelector("button:last-of-type").click()`);
    await loaded(page);
    assert.equal(await ask(page, "location.pathname"), "/tasks/today/t/2");
    assert.deepEqual(await ask(page, see), { ...want, panel: true, list: besides, ...(!besides && { menu: false }), ...(onPhone && { bottom: false, floating: false }) });
    assert.ok(await ask(page, fits));
    assert.ok(await ask(page, `${panel}.scrollWidth <= ${panel}.clientWidth`));
    await click(page, besides ? "Schließen" : onPhone ? "Zurück zu den Aufgaben" : "Schließen");
    await until(page, `!${panel}`);
    assert.deepEqual(await ask(page, see), want);
  }, { tasks: "shared", long: true });
}

inBrowser("without a list, nothing says that there are tasks", "/", wide, async (page) => {
  await until(page, "all('[data-list] li[data-message]').length > 0");
  assert.equal(await ask(page, "!!rail().querySelector('[aria-label^=Aufgaben]')"), false);
  await go(page, "/settings/calendar");
  await click(page, "Liste anlegen");
  await until(page, "document.querySelector('dialog[open] input')");
  await page.type("Garden");
  await page.press("Enter");
  await until(page, "!!rail()?.querySelector('[aria-label^=Aufgaben]')");
  await ask(page, "rail().querySelector('[aria-label^=Aufgaben]').click()");
  await until(page, "all('nav').some((n) => n.innerText.includes('Garden'))");
  assert.equal(await ask(page, "location.pathname"), "/tasks/today");
});

inBrowser("the views, by when tasks are due", "/tasks/today", wide, async (page) => {
  await until(page, rows);
  assert.deepEqual(await ask(page, headings), ["Überfällig", "Heute"]);
  assert.deepEqual(await ask(page, titles), ["Send the photos to Grandma", "Take out the bins", "Candles", "Call the parish hall"]);
  await click(page, "Demnächst");
  await until(page, "location.pathname === '/tasks/soon'");
  assert.deepEqual(await ask(page, headings), ["Sonntag, 27. Dezember", "Montag, 28. Dezember"]);
  await click(page, "Alle Aufgaben");
  await until(page, `${headings}.length > 4`);
  assert.deepEqual(await ask(page, headings), ["Überfällig", "Heute", "Sonntag, 27. Dezember", "Montag, 28. Dezember", "Später", "Ohne Datum"]);
  await click(page, "Erledigt");
  await until(page, `${titles}.join() === "Write the cards"`);
  assert.equal(await ask(page, "!!document.querySelector('[data-tasks] form')"), false);
  // In a list, what belongs to a task is below it.
  await click(page, "To do");
  await until(page, "location.pathname === '/tasks/list/71'");
  await until(page, `${titles}.length === 7`);
  const list = await ask(page, titles);
  assert.deepEqual(list.slice(list.indexOf("Prepare the trip")), ["Prepare the trip", "Pack the suitcase", "Book the train", "File the tax return"]);
  assert.ok(await ask(page, `${row(5)}.getBoundingClientRect().x > ${row(4)}.getBoundingClientRect().x + 20`));
}, T);

inBrowser("a line and Enter is a new task", "/tasks/today", wide, async (page, api) => {
  await until(page, rows);
  await ask(page, "document.querySelector('[data-tasks] form input').focus()");
  await page.type("  Buy stamps ");
  await page.press("Enter");
  await until(page, `${titles}.includes("Buy stamps")`);
  await page.type("Water the plants");
  await page.press("Enter");
  await until(page, `${titles}.includes("Water the plants")`);
  const today = { due: { at: "2026-12-24", allDay: true, timeZone: "" } };
  assert.deepEqual(sent(api, "POST /tasks"), [{ listId: 71, title: "Buy stamps", ...today }, { listId: 71, title: "Water the plants", ...today }]);
  // Elsewhere, there is no date.
  await click(page, "Shopping");
  await until(page, "heading() === 'Shopping'");
  await ask(page, "document.querySelector('[data-tasks] form input').focus()");
  await page.type("Nuts");
  await page.press("Enter");
  await until(page, `${titles}.includes("Nuts")`);
  assert.deepEqual(sent(api, "POST /tasks").at(-1), { listId: 72, title: "Nuts" });
}, T);

inBrowser("several new tasks do not wait for each other", "/tasks/today", wide, async (page, api) => {
  await until(page, rows);
  const go = api.slowDown("POST /tasks");
  await ask(page, "document.querySelector('[data-tasks] form input').focus()");
  for (const title of ["Buy stamps", "Water the plants", "Nuts"]) {
    await page.type(title);
    await page.press("Enter");
    await until(page, "document.querySelector('[data-tasks] form input').value === ''");
  }
  go();
  await until(page, `["Buy stamps", "Water the plants", "Nuts"].every((title) => ${titles}.includes(title))`);
  assert.deepEqual(sent(api, "POST /tasks").map((x) => x.title), ["Buy stamps", "Water the plants", "Nuts"]);
}, T);

inBrowser("what could not be added is still there", "/tasks/today", wide, async (page) => {
  await until(page, rows);
  await ask(page, "document.querySelector('[data-tasks] form input').focus()");
  await page.type("Buy stamps");
  await page.press("Enter");
  await until(page, `${notice}.includes("Nicht hinzugefügt: „Buy stamps“")`);
  assert.equal(await ask(page, "document.querySelector('[data-tasks] form input').value"), "Buy stamps");
}, { ...T, failing: ["POST /tasks"] });

inBrowser("one click ticks off, and can be taken back", "/tasks/today", wide, async (page, api) => {
  await until(page, rows);
  await press(page, box(7));
  await until(page, `!${row(7)}`);
  await until(page, `${notice}.includes("„Candles“ ist erledigt")`);
  assert.deepEqual(sent(api, "PUT /tasks/7"), [{ etag: "1", done: true }]);
  await click(page, "Rückgängig");
  await until(page, `!!${row(7)}`);
  // A repeating one goes on.
  await press(page, box(3));
  await until(page, `${time(notice)}.includes("Das nächste Mal am Do. 31. Dez.")`);
  await until(page, `!${row(3)}`);
  assert.equal(api.toDo.tasks.find((t) => t.id === 3).done, false);
  // What is done can be opened again.
  await click(page, "Erledigt");
  await until(page, `!!${row(10)}`);
  await press(page, box(10));
  await until(page, `!${row(10)}`);
  assert.equal(api.toDo.tasks.find((t) => t.id === 10).done, false);
}, T);

inBrowser("taking something back says nothing in the place of what is newer", "/tasks/today", wide, async (page, api) => {
  await until(page, rows);
  await press(page, box(7));
  await until(page, `${notice}.includes("„Candles“ ist erledigt")`);
  await until(page, `!${row(7)}`);
  // The answer takes long, and the user goes on.
  const answer = api.slowDown("POST /tasks/undo");
  await click(page, "Rückgängig");
  await until(page, `${notice} === ""`);
  await press(page, box(2));
  await until(page, `${notice}.includes("„Call the parish hall“ ist erledigt")`);
  answer();
  await happens(() => api.asked.some((a) => a.startsWith("POST /tasks/undo")));
  await quiet(api);
  assert.match(await ask(page, notice), /„Call the parish hall“ ist erledigt\s+Rückgängig/);
  // Without anything newer, it is said.
  await click(page, "Rückgängig");
  await until(page, `${notice}.includes("Alles ist wie vorher")`);
}, T);

inBrowser("ticking off what someone else has changed", "/tasks/today", wide, async (page, api) => {
  await until(page, rows);
  api.toDo.changeJustBefore(7, { title: "Red candles" });
  await press(page, box(7));
  await until(page, `${notice}.includes("Nicht geändert")`);
  await until(page, `${titles}.includes("Red candles")`);
  assert.equal(api.toDo.tasks.find((t) => t.id === 7).done, false);
}, T);

inBrowser("everything about a task", "/tasks/today/t/2", wide, async (page, api) => {
  await loaded(page);
  assert.equal(await ask(page, `${field("Aufgabe")}.value`), "Call the parish hall");
  assert.equal(await ask(page, `${field("Notizen")}.value`), "Ask about the large hall.");
  await fill(page, "Aufgabe", "Call the hall");
  await pick(page, "Priorität", "high");
  await pick(page, "Wiederholen", "month");
  await pick(page, "Erinnerung", "900");
  await page.press("Enter", { ctrl: true });
  await until(page, `!${panel}`);
  const [{ etag, repeat, ...rest }] = sent(api, "PUT /tasks/2");
  assert.equal(etag, "1");
  assert.equal(repeat.unit, "month");
  assert.deepEqual(rest, { title: "Call the hall", priority: "high", reminder: { secondsBefore: 900 } });
  await until(page, `${titles}.includes("Call the hall")`);
  // Unsaved input is not lost.
  await ask(page, `${row(7)}.querySelector("button:last-of-type").click()`);
  await until(page, `${field("Aufgabe")}?.value === "Candles"`);
  await fill(page, "Aufgabe", "Six candles");
  await ask(page, "button('Demnächst').click()");
  await until(page, `${notice}.includes("Die Aufgabe wurde nicht gespeichert")`);
  await click(page, "Weiter bearbeiten");
  await until(page, `${field("Aufgabe")}?.value === "Six candles"`);
}, T);

inBrowser("a new task with a date, and one that belongs to another", "/tasks/list/71", wide, async (page, api) => {
  await until(page, rows);
  await page.press("c");
  await loaded(page);
  await fill(page, "Aufgabe", "Buy a map");
  await pick(page, "Teil von", "4");
  await ask(page, `${field("Hat ein")}.click()`);
  await until(page, field("Wiederholen"));
  await ask(page, `${panel}.querySelector("[type=submit]").click()`);
  await until(page, `!${panel}`);
  assert.deepEqual(sent(api, "POST /tasks"), [{ listId: 71, title: "Buy a map", parentId: 4, due: { at: "2026-12-24", allDay: true, timeZone: "" } }]);
  await until(page, `${titles}.includes("Buy a map")`);
}, T);

inBrowser("someone else changes the task that is open", "/tasks/today/t/7", wide, async (page, api) => {
  await loaded(page);
  await fill(page, "Aufgabe", "Six candles");
  api.toDo.changeElsewhere(7, { notes: "Red ones", hasNotes: true });
  await ask(page, `${panel}.querySelector("[type=submit]").click()`);
  await until(page, `${panel}.innerText.includes("Red ones")`);
  await click(page, "Überschreiben");
  await until(page, `!${panel}`);
  const saved = api.toDo.tasks.find((t) => t.id === 7);
  assert.deepEqual([saved.title, saved.notes], ["Six candles", "Red ones"]);
}, T);

inBrowser("a task that is gone, and deleting one", "/tasks/today/t/99", wide, async (page, api) => {
  await until(page, `${panel}?.innerText.includes("Diese Aufgabe gibt es nicht mehr.")`);
  await until(page, `!!${row(7)}`);
  await ask(page, `${row(7)}.querySelector("button:last-of-type").click()`);
  await loaded(page);
  await click(page, "Löschen");
  await until(page, `!${row(7)} && !${panel}`);
  await click(page, "Rückgängig");
  await until(page, `!!${row(7)}`);
  assert.equal(api.asked.filter((a) => a.startsWith("DELETE /tasks/7")).length, 1);
}, T);

inBrowser("the keyboard", "/tasks/today", wide, async (page, api) => {
  await until(page, rows);
  await page.press("j");
  await until(page, "location.pathname === '/tasks/today/t/1'");
  await loaded(page);
  await page.press("j");
  await until(page, "location.pathname === '/tasks/today/t/3'");
  await page.press("k");
  await until(page, "location.pathname === '/tasks/today/t/1'");
  await until(page, `${field("Aufgabe")}?.value === "Send the photos to Grandma"`);
  await page.press("e");
  await until(page, `!${row(1)}`);
  assert.equal(api.toDo.tasks.find((t) => t.id === 1).done, true);
  await page.press("Escape");
  await until(page, `!${panel}`);
}, T);

inBrowser("a list of someone else that can only be read", "/tasks/today", wide, async (page) => {
  await until(page, `!!${row(11)}`);
  assert.ok(await ask(page, `${box(11)}.disabled`));
  assert.ok(await ask(page, "!!document.querySelector('nav [role=group][aria-label=\"Geteilt von tom\"]')"));
  assert.equal(await ask(page, "[...document.querySelectorAll('[data-tasks] form option')].length"), 2);
  await ask(page, `${row(11)}.querySelector("button:last-of-type").click()`);
  await loaded(page);
  assert.ok(await ask(page, `${panel}.querySelector("fieldset").disabled`));
  assert.equal(await ask(page, `!!${panel}.querySelector("[type=submit]")`), false);
}, { tasks: "shared" });

inBrowser("leaving a list out, and changing it", "/tasks/today", wide, async (page) => {
  await until(page, `!!${row(7)}`);
  await click(page, "Mehr zu Shopping");
  await click(page, "In Heute, Demnächst und Alle weglassen");
  await until(page, `!${row(7)}`);
  await click(page, "Mehr zu Shopping");
  await click(page, "Liste ändern");
  await until(page, "document.querySelector('dialog[open] input')?.value === 'Shopping'");
}, T);

inBrowser("due tasks in the calendar", "/calendar/week/2026-12-24", wide, async (page, api) => {
  const due = (id) => `document.querySelector('[data-due="${id}"]')`;
  await until(page, `!!${due(2)}`);
  assert.equal(await ask(page, "all('[data-due]').length"), 5);
  assert.ok(await ask(page, `${due(2)}.innerText.includes("11:00 Call the parish hall")`));
  await press(page, `${due(7)}.querySelector('[role=checkbox]')`);
  await until(page, `!${due(7)}`);
  assert.equal(api.toDo.tasks.find((t) => t.id === 7).done, true);
  await ask(page, `${due(2)}.querySelector("button:last-of-type").click()`);
  await loaded(page);
  assert.equal(await ask(page, "location.pathname"), "/tasks/today/t/2");
  await page.press("Escape");
  await until(page, "location.pathname === '/calendar/week/2026-12-24'");
  // Whoever does not want that says so in the settings.
  await go(page, "/settings/calendar");
  await until(page, "all('label').some((l) => l.innerText.includes('Aufgaben im Kalender'))");
  await ask(page, "all('label').find((l) => l.innerText.includes('Aufgaben im Kalender')).querySelector('input').click()");
  await until(page, "!all('label').find((l) => l.innerText.includes('Aufgaben im Kalender')).querySelector('input').checked");
  await happens(() => api.asked.some((a) => a.startsWith("PATCH /preferences"))); // the page does not wait for the server
  await go(page, "/calendar/week/2026-12-24");
  await until(page, "all('[data-event]').length > 0");
  assert.equal(await ask(page, "all('[data-due]').length"), 0);
}, T);

inBrowser("a task from a message, and back to it", "/inbox/m/1001", wide, async (page, api) => {
  await until(page, "document.body.innerText.includes('Hi everyone')");
  const subject = api.messages.find((m) => m.id === 1001).subject;
  await click(page, "Mehr");
  await click(page, "Daraus eine Aufgabe machen");
  await loaded(page);
  assert.equal(await ask(page, `${field("Aufgabe")}.value`), subject);
  await ask(page, `${panel}.querySelector("[type=submit]").click()`);
  // Then the message is there again.
  await until(page, "location.pathname === '/inbox/m/1001'");
  const [{ title, url }] = sent(api, "POST /tasks");
  assert.equal(title, subject);
  assert.ok(url.endsWith(`/message/${encodeURIComponent("<1001@example.org>")}`));
  // It has been moved since.
  const other = api.mailboxes.find((b) => b.accountId === 1 && b.role === "archive");
  api.messages.find((m) => m.id === 1001).mailboxId = other.id;
  await go(page, `/tasks/all/t/${api.toDo.tasks.at(-1).id}`);
  await click(page, "Nachricht zeigen");
  await until(page, `location.pathname.endsWith("/${other.id}/m/1001")`);
  await until(page, "document.body.innerText.includes('Hi everyone')");
  await go(page, `/message/${encodeURIComponent("<nobody@example.org>")}`);
  await until(page, "document.body.innerText.includes('Diese Nachricht gibt es nicht mehr')");
}, T);

inBrowser("the search finds tasks", "/search", wide, async (page) => {
  await until(page, "document.activeElement.type === 'search'");
  await page.type("parish");
  await until(page, `!!${row(2)}`);
  await ask(page, `${row(2)}.querySelector("button:last-of-type").click()`);
  await loaded(page);
  await page.press("Escape");
  await until(page, "location.pathname === '/search'");
}, T);

inBrowser("after travelling, the search asks for the days of the new time zone", "/search", wide, async (page, api) => {
  await until(page, "document.activeElement.type === 'search'");
  await page.type("parish");
  await until(page, `!!${row(2)}`);
  await page.travel("Asia/Tokyo");
  await page.type(" hall");
  await happens(() => ["/search", "/search/tasks", "/search/contacts", "/search/calendar"].every((path) => sent(api, `POST ${path}`).at(-1)?.query === "parish hall"));
  for (const path of ["/search", "/search/tasks", "/search/contacts", "/search/calendar"]) {
    const [before, after] = [sent(api, `POST ${path}`)[0], sent(api, `POST ${path}`).at(-1)];
    assert.deepEqual([before.timeZone, after.timeZone], ["Europe/Berlin", "Asia/Tokyo"], path);
  }
}, T);

inBrowser("times of reminders look as they do where the user is", "/tasks/today/t/7", { ...wide, language: "en-GB" }, async (page) => {
  await until(page, "[...document.querySelectorAll('option')].some((o) => o.text === 'At 09:00 on that day')");
}, { ...T, language: "en" });

inBrowser("a long list", "/tasks/list/71", wide, async (page) => {
  await until(page, rows);
  assert.equal(await ask(page, "all('[data-task]').length <= 200 && document.querySelectorAll('[data-task]').length"), 200);
  await click(page, "200 weitere zeigen");
  await until(page, "document.querySelectorAll('[data-task]').length === 400");
}, { ...T, manyTasks: 5000 });

for (const [name, size, least] of [["computers", wide, 44], ["phones", phone, 48]]) {
  inBrowser(`every target is large enough on ${name}`, "/tasks/all", size, async (page) => {
    await until(page, rows);
    // Seven days next to each other are as wide as there is room for, see the tests of the calendar.
    const small = tooSmall(least).replace("if (b.disabled ||", "if (b.disabled || b.matches('[aria-pressed], [data-day]') ||");
    assert.deepEqual(await ask(page, small), [], "list");
    if (least === 48) {
      await ask(page, "all('[data-menu]')[0].click()");
      await until(page, drawer);
      await until(page, `${drawer}.innerText.includes("Shopping")`);
      assert.deepEqual(await ask(page, small.replace("all(", `[...${drawer}.querySelectorAll(`).replace(").filter(", ")].filter(")), [], "drawer");
      await page.press("Escape");
      await until(page, `!${drawer}`);
    }
    await ask(page, `${row(3)}.querySelector("button:last-of-type").click()`);
    await loaded(page);
    assert.deepEqual(await ask(page, small), [], "form");
    await go(page, "/calendar/list/2026-12-24");
    await until(page, "all('[data-due]').length > 0");
    assert.deepEqual(await ask(page, small), [], "calendar");
  }, { tasks: "shared" });
}
});
