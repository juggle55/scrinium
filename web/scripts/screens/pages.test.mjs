// Pages that are loaded only when they are opened, in a real browser. Part of screens.test.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, happens, inBrowser, phone, quiet, until, wide } from "../browser.mjs";
import { answer, field, never, path, stored, words } from "../writing.mjs";

const missing = "[...document.querySelectorAll('[role=alert]')].some((a) => visible(a) && a.innerText.includes('Diese Seite ließ sich nicht laden.'))";
/** Waits until the browser has got the file of a page. */
const got = (api, file) => happens(() => api.files.some((f) => f.startsWith(`/src/${file}.tsx`)));

const parts = {
  "calendar/CalendarPage": ["Kalender", "/calendar/week/2026-12-24"],
  "contacts/ContactsPage": ["Kontakte", "/contacts"],
  "tasks/TasksPage": ["Aufgaben", "/tasks"],
  "settings/SettingsPage": [undefined, "/settings/accounts"],
};

describe("pages in files of their own", { concurrency: 4 }, () => {
inBrowser("all of them are there soon after the inbox, before anyone opens one", "/", wide, async (page, api) => {
  for (const file of ["Compose", ...Object.keys(parts)]) {
    await got(api, file);
  }
  assert.equal(await page.run("location.pathname"), "/");
});

for (const [file, [button, address]] of Object.entries(parts)) {
  inBrowser(`${file} says that its file is gone, and shows the page once it is back`, "/", wide, async (page, api) => {
    await until(page, "subjects().length > 0");
    if (button) {
      await click(page, button);
    } else {
      await page.goto(`${await page.run("location.origin")}${address}`);
    }
    await until(page, `location.pathname.startsWith("${address.split("/").slice(0, 2).join("/")}") && ${missing}`);
    assert.ok(api.missed.length > 0);
    // The rest still works, and the button is large enough for a finger.
    assert.equal(await ask(page, "!!rail() && button('Noch einmal versuchen').getBoundingClientRect().height >= 44"), true);
    api.missing = undefined;
    await click(page, "Noch einmal versuchen");
    await until(page, `document.readyState === "complete" && !${missing} && !!document.querySelector("main")`);
    await got(api, file);
  }, { missing: new RegExp(`/src/${file}\\.tsx`), tasks: true });
}

inBrowser("what was missing before anyone opened it is tried again, without a word about it", "/", wide, async (page, api) => {
  await got(api, "settings/SettingsPage"); // the last one
  assert.equal(api.missed.length, 2); // it is tried twice
  assert.equal(await ask(page, missing), false);
  await click(page, "Kontakte");
  await until(page, missing);
  assert.equal(api.missed.length, 4);
}, { missing: /\/src\/contacts\/ContactsPage\.tsx/ });

inBrowser("one lost request does not matter", "/", wide, async (page, api) => {
  await click(page, "Kalender");
  await happens(() => api.missed.length === 1);
  api.missing = undefined;
  await until(page, "!!document.querySelector('main') && document.querySelector('main').innerText.includes('KW')");
  assert.equal(await ask(page, missing), false);
}, { missing: /\/src\/calendar\/CalendarPage\.tsx/ });

inBrowser("on a phone it can be read, and the way back is there", "/", phone, async (page) => {
  await until(page, "subjects().length > 0");
  await click(page, "Kalender");
  await until(page, missing);
  assert.equal(await ask(page, "document.documentElement.scrollWidth <= innerWidth"), true);
  await page.run("history.back()");
  await until(page, `${path("/")} && subjects().length > 0 && !${missing}`);
}, { missing: /\/src\/calendar\/CalendarPage\.tsx/ });

inBrowser("what was written is stored if the next page is missing, and is there after loading again", "/m/1001", { ...wide, ...never }, async (page, api) => {
  await answer(page);
  await click(page, "Kalender");
  await until(page, missing);
  await stored(page, api);
  api.missing = undefined;
  await page.run("window.old = true");
  await click(page, "Noch einmal versuchen");
  await until(page, `!window.old && ${path("/calendar/week/2026-12-24")} && !${missing}`);
  await quiet(api);
  await stored(page, api);
  assert.deepEqual(page.questions(), []);
}, { missing: /\/src\/calendar\/CalendarPage\.tsx/ });

inBrowser("the form for writing is missing: the draft is there, and opens after loading again", "/m/1001", wide, async (page, api) => {
  await until(page, "button('Antworten')");
  await click(page, "Antworten");
  await until(page, `location.pathname.includes("/compose/") && ${missing}`);
  api.missing = undefined;
  await click(page, "Noch einmal versuchen");
  await until(page, `!${missing} && !!${field}`);
}, { missing: /\/src\/Compose\.tsx/ });

inBrowser("after an update it says so, instead of blaming the connection", "/", wide, async (page) => {
  await until(page, "subjects().length > 0");
  await page.run("import('/src/install.ts').then((m) => m.newVersion.set(true))");
  await click(page, "Kalender");
  await until(page, `${missing} && all('[role=alert]').some((a) => a.innerText.includes("Es gibt eine neue Version"))`);
  assert.equal(await ask(page, "all('[role=alert]').some((a) => a.innerText.includes('keine Verbindung'))"), false);
}, { missing: /\/src\/calendar\/CalendarPage\.tsx/ });

inBrowser("a page that is there shows at once, without an empty moment", "/", wide, async (page, api) => {
  await got(api, "settings/SettingsPage"); // the last one, so the calendar is there
  await until(page, "button('Kalender')");
  // The first picture after the click has it already.
  assert.equal(await ask(page, `new Promise((done) => { button("Kalender").click(); requestAnimationFrame(() => requestAnimationFrame(() => done(!!document.querySelector("main")))); })`), true);
});
});
