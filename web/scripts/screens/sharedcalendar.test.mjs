// Calendars and address books that others share, in a real browser with a made-up API. See
// browser.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, drawer, happens, inBrowser, phone, until, wide } from "../browser.mjs";
import { path } from "../writing.mjs";

const day = "/calendar/day/2026-12-24";
const shared = { sharedCalendars: true };
const event = (id) => `document.querySelector('[data-view] [data-event^="${id}:"]')`;
const panel = "document.querySelector('[data-panel]')";
const column = "document.querySelector('nav[aria-label=Kalender]')";
/** An account, or someone who shares something, with what is below. */
const section = (title) => `[...document.querySelectorAll("nav [role=group]")].find((s) => s.ariaLabel === ${JSON.stringify(title)})`;
const box = (title, name) => `[...(${section(title)}?.querySelectorAll("label") ?? [])].find((l) => l.innerText.includes(${JSON.stringify(name)}))?.querySelector("input")`;
/** The same for what has no box, such as an address book. */
const entry = (title, name) => `${section(title)}?.querySelector("span[title='${name}']")`;
const options = (label) => `[...([...document.querySelectorAll("[data-panel] label")].find((l) => l.innerText.startsWith(${JSON.stringify(label)}))?.querySelectorAll("option") ?? [])].map((o) => o.text)`;
const choose = (page, label, option) =>
  ask(page, `(() => { const s = [...document.querySelectorAll("[data-panel] label")].find((l) => l.innerText.startsWith(${JSON.stringify(label)})).querySelector("select"); Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, "value").set.call(s, [...s.options].find((o) => o.text === ${JSON.stringify(option)}).value); s.dispatchEvent(new Event("change", { bubbles: true })); })()`);
const openEvent = async (page, id) => {
  await until(page, event(id));
  await ask(page, `${event(id)}.click()`);
  await until(page, `${panel}?.querySelector("dl")`);
};

describe("calendars and contacts that others share", { concurrency: 4 }, () => {
inBrowser("shared calendars are below one's own, and can be hidden there", day, wide, async (page, api) => {
  await until(page, `${event(801)} && ${box("Geteilt von anna", "Choir")}?.checked`);
  assert.ok(await ask(page, `!!${box("Geteilt von tom", "Practice")}`));
  // They are not Robin's to change, so the only button opens and closes the list.
  assert.equal(await ask(page, `${section("Geteilt von anna")}.querySelectorAll("button").length`), 1);
  assert.equal(await ask(page, `${section("Scrinium")}.innerText.includes("Choir")`), false);
  await ask(page, `${box("Geteilt von anna", "Choir")}.click()`);
  await until(page, `!${event(801)} && ${event(822)} && ${box("Geteilt von anna", "Choir")} && !${box("Geteilt von anna", "Choir")}.checked`);
  await ask(page, `${box("Geteilt von anna", "Choir")}.click()`);
  await until(page, event(801));
  await happens(() => api.asked.filter((a) => a.startsWith("PATCH")).length > 1);
  assert.deepEqual(api.asked.filter((a) => a.startsWith("PATCH")), ['PATCH /shared/11 {"hidden":true}', 'PATCH /shared/11 {"hidden":false}']);
}, shared);

for (const [size, at] of [[wide, day], [phone, day], [wide, "/contacts"]]) {
  inBrowser(`the list of an owner can be closed, and stays closed, at ${size.width} px on ${at}`, at, size, async (page, api) => {
    const name = at === "/contacts" ? "Singers" : "Choir";
    const fold = `${section("Geteilt von anna")}?.querySelector("button[aria-expanded]")`;
    const start = async () => {
      if (size === phone) {
        await click(page, "Menü");
      }
      await until(page, fold);
    };
    await start();
    assert.ok(await ask(page, `!!${entry("Geteilt von anna", name)} && ${fold}.ariaExpanded === "true"`));
    assert.ok(await ask(page, `${fold}.getBoundingClientRect().height >= ${size === phone ? 48 : 44}`));
    await ask(page, `${fold}.click()`);
    await until(page, `${fold}.ariaExpanded === "false" && !${entry("Geteilt von anna", name)}`);
    if (at === day) {
      // Its events stay, and the other list is another one.
      await until(page, `${event(801)} && ${box("Geteilt von tom", "Practice")}`);
      api.share(api.received().map((r) => (r.owner === "anna" ? { ...r, state: "stopped" } : r)));
      await until(page, `${section("Geteilt von anna")}.innerText.includes("neu verbinden")`); // that shows all the same
    }
    await page.reload();
    await start();
    assert.equal(await ask(page, `${fold}.ariaExpanded`), "false");
    await ask(page, `${fold}.click()`);
    await until(page, entry("Geteilt von anna", name));
    assert.equal(await ask(page, "localStorage.getItem('scrinium.closedLists')"), null);
  }, shared);
}

for (const [at, title, name] of [[day, "Scrinium", "Family"], ["/contacts", "Scrinium", "Contacts"]]) {
  inBrowser(`an account can be closed on ${at}, and new ones still created in it`, at, wide, async (page) => {
    const fold = `${section(title)}?.querySelector("button[aria-expanded]")`;
    await until(page, `${fold} && ${entry(title, name)}`);
    await ask(page, `${fold}.click()`);
    await until(page, `${fold}.ariaExpanded === "false" && !${entry(title, name)}`);
    // The lists of others are not concerned.
    assert.equal(await ask(page, `${section("Geteilt von anna")}.querySelector("button").ariaExpanded`), "true");
    assert.equal(await ask(page, `${section(title)}.querySelectorAll("button").length`), 2);
    await page.reload();
    await until(page, `${fold}?.ariaExpanded === "false"`);
    await ask(page, `[...${section(title)}.querySelectorAll("button")].at(-1).click()`);
    await until(page, "document.querySelector('dialog[open]')");
  }, shared);
}

inBrowser("logging out forgets which lists are closed", day, wide, async (page, api) => {
  const fold = `${section("Geteilt von anna")}?.querySelector("button[aria-expanded]")`;
  await until(page, fold);
  await ask(page, `${fold}.click()`);
  await until(page, "localStorage.getItem('scrinium.closedLists')?.includes('anna')");
  api.endSession();
  await until(page, "document.querySelector('input[type=password]') && !localStorage.getItem('scrinium.closedLists')");
}, shared);

inBrowser("a private event says only that someone is busy", day, wide, async (page) => {
  await until(page, event(821));
  assert.ok(await ask(page, `${event(821)}.innerText.includes("Beschäftigt") && ${event(821)}.ariaLabel.includes("Practice, geteilt von tom")`));
  await ask(page, `${event(821)}.click()`);
  await openEvent(page, 822); // nothing has opened before
  assert.ok(await ask(page, `${panel}.innerText.includes("Surgery hours") && ${panel}.innerText.includes("Practice, geteilt von tom")`));
  assert.equal(await ask(page, `!!${panel}.querySelector("[aria-label^=Löschen], [aria-label='Termin ändern']")`), false);
}, shared);

inBrowser("changing a shared event stays with its owner, without participants", day, wide, async (page, api) => {
  await openEvent(page, 801);
  assert.ok(await ask(page, `${panel}.innerText.includes("Mit dir geteilt")`)); // where to turn on reminders
  await click(page, "Termin ändern");
  await until(page, `${options("Kalender")}.length > 0`);
  assert.deepEqual(await ask(page, options("Kalender")), ["Choir, geteilt von anna"]);
  assert.ok(await ask(page, `${panel}.innerText.includes("Einladen kannst du nur in deinen eigenen Kalendern.")`));
  await ask(page, "document.querySelector('[data-panel] form').requestSubmit()");
  await until(page, `!document.querySelector("[data-panel] form")`);

  await openEvent(page, 802);
  assert.ok(await ask(page, `${panel}.innerText.includes("Termine mit Teilnehmern kann nur anna ändern")`));
  assert.equal(await ask(page, "!!button('Termin ändern')"), false);
  assert.equal(api.asked.some((a) => a.startsWith("PUT /calendar")), false);
}, shared);

inBrowser("a new event can go to someone else, and then invites nobody", day, wide, async (page, api) => {
  await click(page, "Neuer Termin");
  await until(page, `${options("Kalender")}.length > 1`);
  const all = await ask(page, options("Kalender"));
  assert.equal(all[0], "Family"); // one's own come first
  assert.ok(all.includes("Choir, geteilt von anna") && !all.some((o) => o.startsWith("Practice")));
  await choose(page, "Kalender", "Choir, geteilt von anna");
  await until(page, `${panel}.innerText.includes("Einladen kannst du nur in deinen eigenen Kalendern.")`);
  await ask(page, "document.querySelector('[data-panel] form').requestSubmit()");
  await until(page, `!document.querySelector("[data-panel] form")`);
  const body = JSON.parse(api.asked.findLast((a) => a.startsWith("POST /calendar/events {")).slice("POST /calendar/events ".length));
  assert.equal(body.calendarId, 81);
  assert.deepEqual(body.attendees ?? [], []);
}, shared);

inBrowser("without a login of one's own, there is what others share", day, wide, async (page) => {
  await until(page, `${event(801)} && ${section("Geteilt von anna")}`);
  assert.equal(await ask(page, `!!${section("Scrinium")}`), false);
  await click(page, "Kontakte");
  await until(page, `document.querySelector("main, [data-list]").innerText.includes("Clara")`);
  assert.equal(await ask(page, "document.querySelectorAll('[data-list] li').length"), 1);
}, { ...shared, login: false });

inBrowser("without a login and without shares, the page says how to get one", day, wide, async (page) => {
  await until(page, "button('Einstellungen öffnen')");
}, { login: false, received: [] });

inBrowser("a shared contact, and where it can go", "/contacts/901", wide, async (page) => {
  await until(page, `heading() === "Clara Wells" && ${section("Geteilt von anna")}`);
  await until(page, `document.querySelector("main [title='Singers, geteilt von anna']")?.innerText.includes("anna · Singers")`);
  await click(page, "Kontakt ändern");
  await until(page, `document.querySelector("form select option")`);
  const books = await ask(page, `[...document.querySelectorAll("form select")].map((s) => [...s.options].map((o) => o.text)).find((o) => o.some((x) => x.includes("Singers")))`);
  assert.deepEqual(books, ["Singers, geteilt von anna"]);
}, shared);

inBrowser("reminders for a shared calendar are a choice", "/settings/shared", phone, async (page, api) => {
  const remind = (n) => `[...document.querySelectorAll("main label")].filter((l) => l.innerText.includes("An die Termine erinnern"))[${n}]?.querySelector("input")`;
  await until(page, remind(1));
  assert.equal(await ask(page, `!!${remind(2)}`), false); // not for contacts
  assert.equal(await ask(page, `${remind(0)}.checked`), false);
  await ask(page, `${remind(0)}.click()`);
  await until(page, `${remind(0)}.checked`);
  // The box shows it before the server has heard of it.
  for (const end = Date.now() + 30_000; !api.asked.includes('PATCH /shared/11 {"remind":true}'); await new Promise((resolve) => setTimeout(resolve, 10))) {
    assert.ok(Date.now() < end, "not sent");
  }
}, shared);

inBrowser("the owner has to connect the calendar server again", day, wide, async (page, api) => {
  await until(page, event(801));
  api.share(api.received().map((r) => (r.owner === "anna" ? { ...r, state: "stopped" } : r)));
  await until(page, `${section("Geteilt von anna")}.innerText.includes("anna muss den Kalenderserver neu verbinden.")`);
  api.share([]);
  await until(page, `!${event(801)} && !${section("Geteilt von anna")}`);
}, shared);

inBrowser("on phones, shared calendars are in the drawer", day, phone, async (page) => {
  await until(page, event(801));
  await click(page, "Menü");
  await until(page, `${drawer}?.querySelector("[role=group][aria-label='Geteilt von anna']")`);
  const small = `[...${drawer}.querySelectorAll("label")].filter((b) => b.getBoundingClientRect().height < 44).map((b) => b.innerText)`;
  assert.deepEqual(await ask(page, small), []);
  assert.equal(await ask(page, "document.documentElement.scrollWidth <= innerWidth"), true);
  await page.press("Escape");
  await until(page, `!${drawer}`);
  await ask(page, `${event(801)}.click()`);
  await until(page, `${panel}?.innerText.includes("Choir, geteilt von anna") && ${path(day)}`);
}, shared);
});
