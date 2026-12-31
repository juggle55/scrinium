// The columns of the calendar, the tasks and the contacts in a real browser, with a made-up API: everything
// by account, then what belongs to none, then what others share. See browser.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, drawer, happens, inBrowser, phone, tooSmall, until, wide } from "../browser.mjs";
import { sent, type } from "../settings.mjs";

const full = { allInOne: true, tasks: true, sharedCalendars: true, subscribed: "works", birthdays: { shown: true } };
const dialog = "document.querySelector('dialog[open]:not(:has([data-drawer]))')";
const group = (name) => `[...document.querySelectorAll("nav [role=group]")].find((g) => g.ariaLabel === ${JSON.stringify(name)} && visible(g))`;
const names = (name) => `[...(${group(name)}?.querySelectorAll("span[title]") ?? [])].map((s) => s.title).filter((t) => t !== "nur lesen" && !t.startsWith("Dieses Konto"))`;

/** What each part has: its address, the sections with their rows, and what is in some of them. */
const parts = {
  calendar: ["/calendar", {
    "one account": [{ accounts: 1, allInOne: true }, { Konten: ["Personal"] }, { Personal: ["Family", "Work", "Holidays"] }],
    "one only for calendars": [{}, { Konten: ["Scrinium"] }, { Scrinium: ["Family", "Work", "Holidays"] }],
    everything: [full, { Konten: ["Personal", "Work", "Club"], "Andere Kalender": [], Geteilt: ["Geteilt von anna", "Geteilt von tom"] }, { Personal: ["Family"], Work: ["Work"], Club: ["Holidays"], "Geteilt von anna": ["Choir"] }],
  }],
  tasks: ["/tasks/today", {
    "one account": [{ accounts: 1, allInOne: true, tasks: true }, { Konten: ["Personal"] }, { Personal: ["To do", "Shopping"] }],
    everything: [full, { Konten: ["Personal", "Work", "Club"] }, { Personal: ["To do"], Work: ["Shopping"], Club: [] }],
    "a list of someone else": [{ tasks: "shared" }, { Konten: ["Scrinium"], Geteilt: ["Geteilt von tom"] }, {}],
  }],
  contacts: ["/contacts", {
    "one account": [{ accounts: 1, allInOne: true }, { Konten: ["Personal"], Gruppen: [] }, { Personal: ["Contacts", "Club"] }],
    everything: [full, { Konten: ["Personal", "Work", "Club"], Gruppen: [], Geteilt: ["Geteilt von anna"] }, { Personal: ["Contacts"], Work: ["Club"], Club: [], "Geteilt von anna": ["Singers"] }],
  }],
};

describe("the columns by account", { concurrency: 4 }, () => {
for (const [part, [path, homes]] of Object.entries(parts)) {
  for (const [what, [options, sections, inside]] of Object.entries(homes)) {
    for (const [width, dark] of [[390, false], [1024, true], [1440, false], [1440, true]]) {
      inBrowser(`${part}, ${what}, at ${width} px${dark ? ", dark" : ""}`, path, { width, height: 900, dark }, async (page) => {
        const small = width < 1200;
        if (small) {
          await until(page, "all('[data-menu]').length > 0");
          await ask(page, "all('[data-menu]')[0].click()");
          await until(page, drawer);
        }
        const column = small ? `${drawer}.querySelector("nav")` : "all('nav')[1]";
        const seen = `Object.fromEntries([...${column}.querySelectorAll("section")].filter((s) => !s.querySelector("[data-day]")).map((s) => [s.ariaLabel, [...s.querySelectorAll("[role=group]")].map((g) => g.ariaLabel)]))`;
        await until(page, `JSON.stringify(${seen}) === ${JSON.stringify(JSON.stringify(sections))}`);
        for (const [name, rows] of Object.entries(inside)) {
          await until(page, `${names(name)}.join() === ${JSON.stringify(rows.join())}`);
        }
        assert.equal(await ask(page, `[${column}, document.documentElement].every((e) => e.scrollWidth <= e.clientWidth + 1)`), true);
        const rows = await ask(page, `[...new Set([...${column}.querySelectorAll("[role=group] > div:first-child, [role=group] label")].map((r) => Math.round(r.getBoundingClientRect().height)))]`);
        assert.deepEqual(rows, [width === 390 ? 48 : 44]);
        if (!small) {
          // The days of the small month are smaller by choice.
          assert.deepEqual((await ask(page, tooSmall(44))).filter((s) => !/^\d/.test(s) && !/ (35|36)x/.test(s) && part !== "calendar"), []);
        }
      }, options);
    }
  }
}

inBrowser("a calendar is shown and hidden with its box, also with the keyboard, and stays so", "/calendar/week/2026-12-24", wide, async (page, api) => {
  const box = `${group("Work")}.querySelector("input")`;
  const event = "document.querySelector('[data-view]').innerText.includes('Team meeting')";
  await until(page, `${group("Work")} && ${event}`);
  const look = `(() => { const s = getComputedStyle(${box}); return [${box}.checked, s.backgroundColor, s.borderTopColor, !!${box}.parentElement.querySelector("svg")]; })()`;
  const blue = "rgb(63, 110, 158)";
  assert.deepEqual(await ask(page, look), [true, blue, blue, true]);
  await ask(page, `${group("Work")}.querySelector("label").click()`);
  await until(page, `!${event}`);
  assert.deepEqual(await ask(page, look), [false, "rgba(0, 0, 0, 0)", blue, false]);
  await happens(() => sent(api, "PATCH /calendars/2").length === 1);
  await page.reload();
  await until(page, `${group("Work")} && !${box}.checked && document.querySelector("[data-view]").innerText.includes("Dentist") && !${event}`);
  await ask(page, `${box}.focus()`);
  await page.press(" ");
  await until(page, `${box}.checked && ${event}`);
  await happens(() => sent(api, "PATCH /calendars/2").length === 2);
  assert.deepEqual(sent(api, "PATCH /calendars/2"), [{ hidden: true }, { hidden: false }]);
}, full);

inBrowser("other calendars can be hidden, too", "/calendar/week/2026-12-24", wide, async (page, api) => {
  const other = "document.querySelector('nav section[aria-label=\"Andere Kalender\"]')";
  await until(page, `${other}?.innerText.includes("Geburtstage") && document.querySelector("[data-view]").innerText.includes("Winter break")`);
  assert.deepEqual(await ask(page, `[...${other}.querySelectorAll("label")].map((l) => l.innerText.trim())`), ["School holidays", "Geburtstage"]);
  await ask(page, `${other}.querySelector("label").click()`);
  await until(page, `!document.querySelector("[data-view]").innerText.includes("Winter break")`);
  await ask(page, `${other}.querySelectorAll("label")[1].click()`);
  await happens(() => sent(api, "PATCH /calendars/birthdays").length + api.asked.filter((a) => /birthdays.*"hidden":true/.test(a)).length > 0);
}, full);

inBrowser("accounts that are paused or only read have nothing to add, and say so", "/calendar", wide, async (page) => {
  await until(page, `${group("Club")} && ${group("Work")}.innerText.includes("pausiert")`);
  const add = (name) => `!!button("Neuer Kalender in ${name}")`;
  assert.deepEqual(await ask(page, `[${add("Personal")}, ${add("Work")}, ${add("Club")}]`), [false, false, true]);
  assert.ok(await ask(page, `!!${group("Personal")}.querySelector("[role=img], [title] svg")`));
}, { ...full, readOnly: [1], paused: [2] });

inBrowser("the first list of an account is created in its row", "/tasks/today", wide, async (page, api) => {
  await click(page, "Neue Liste in Club");
  await until(page, dialog);
  assert.equal(await ask(page, `!!${dialog}.querySelector("select")`), false);
  await ask(page, `${dialog}.querySelector("input:not([type=checkbox]):not([type=radio])").focus()`);
  await page.type("Festival");
  await ask(page, `${dialog}.querySelector("form").requestSubmit()`);
  await until(page, `!${dialog} && ${names("Club")}.join() === "Festival"`);
  assert.equal(sent(api, "POST /tasks/lists")[0].accountId, 3);
}, full);

inBrowser("what is closed stays closed, for each part by itself", "/calendar", wide, async (page) => {
  const fold = (name) => `${group(name)}.querySelector("button[aria-expanded]")`;
  await until(page, `${group("Work")} && ${names("Work")}.length === 1`);
  await ask(page, `${fold("Work")}.click()`);
  await until(page, `${fold("Work")}.ariaExpanded === "false" && ${names("Work")}.length === 0`);
  await page.reload();
  await until(page, `${group("Work")} && ${names("Personal")}.length === 1 && ${names("Work")}.length === 0`);
  await click(page, "Kontakte");
  await until(page, `${group("Work")} && ${names("Work")}.join() === "Club"`);
}, full);

const marks = "[...new Set([...document.querySelectorAll('li[data-contact] [data-account]')].map((m) => m.title))].sort().join()";
const chosen = "current(all('nav')[1])";
inBrowser("all contacts say whose they are, and those of one address book do not", "/contacts", wide, async (page, api) => {
  await until(page, `${marks} === "Personal,Work,anna" && ${chosen} === "Alle Kontakte"`);
  const count = (row) => `Number([...${row}.querySelectorAll("span[aria-hidden]")].find((n) => /^\\d+$/.test(n.textContent))?.textContent)`;
  const total = await ask(page, count("all('nav')[1].querySelector('button')"));
  assert.equal(total, await ask(page, `Number(/(\\d+) Kontakte/.exec(document.querySelector("[data-list]").innerText)[1])`));
  await ask(page, `${group("Personal")}.querySelector("span[title=Contacts]").closest("button").click()`);
  await until(page, `heading() === "Contacts" && ${marks} === "" && ${chosen} === "Contacts"`);
  // A new one goes there, whatever was used last.
  await click(page, "Neuer Kontakt");
  await until(page, "heading() === 'Neuer Kontakt'");
  await type(page, "Vorname", "Nora");
  await ask(page, "document.querySelector('main form').requestSubmit()");
  await happens(() => sent(api, "POST /contacts").length === 1);
  assert.equal(sent(api, "POST /contacts")[0].addressBookId, 1);
  await click(page, "Wieder alle Kontakte zeigen");
  await until(page, `${marks} === "Personal,Work,anna" && ${chosen} === "Alle Kontakte"`);
}, full);

inBrowser("while a new contact is being saved, another cannot be begun", "/contacts", wide, async (page, api) => {
  await click(page, "Neuer Kontakt");
  await until(page, "heading() === 'Neuer Kontakt'");
  await type(page, "Vorname", "Nora");
  const go = api.slowDown("POST /contacts");
  await ask(page, "document.querySelector('main form').requestSubmit()");
  await until(page, "document.querySelector('main form [type=submit]').disabled");
  assert.equal(await ask(page, "button('Neuer Kontakt').disabled"), true);
  go();
  await until(page, "!document.querySelector('main form') && heading().includes('Nora')");
  assert.equal(sent(api, "POST /contacts").length, 1);
}, full);

inBrowser("on a phone, choosing an address book closes the drawer", "/contacts", phone, async (page) => {
  await until(page, `${marks} === "Personal,Work,anna"`);
  await click(page, "Menü");
  await until(page, `${drawer} && ${group("Work")}`);
  await ask(page, `${group("Work")}.querySelector("span[title=Club]").closest("button").click()`);
  await until(page, `!document.querySelector("dialog[open]") && heading() === "Club" && ${marks} === ""`);
}, full);

inBrowser("the tag of a contact has its account and address book", "/contacts/3", wide, async (page) => {
  await until(page, `document.querySelector("[data-panel]")?.innerText.includes("Work · Club") && document.querySelector("[data-panel] p [aria-label='nur lesen']")`);
}, full);
});
