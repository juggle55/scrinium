// Mail that others share, in a real browser with a made-up API. See browser.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, drawer, inBrowser, phone, tooSmall, until, wide } from "../browser.mjs";
import { field, notice, path } from "../writing.mjs";

const mail = { sharedMail: true };
const office = "Choir office, geteilt von anna";
const bills = "Bills, geteilt von tom";
const main = "document.querySelector('main').innerText";
const row = (id) => `document.querySelector('li[data-message="${id}"]')`;
const there = (...ids) => `subjects().length > 0 && ${JSON.stringify(ids)}.every((id) => document.querySelector('li[data-message="' + id + '"]'))`;
const openRow = (page, id) => ask(page, `${row(id)}.querySelector("button").click()`);

describe("mail that others share", { concurrency: 4 }, () => {
inBrowser("each share has a row below the accounts, with its folders", "/", wide, async (page) => {
  await until(page, `button(${JSON.stringify(office)})`);
  const part = `[...folders().querySelectorAll("section")].at(-1)`;
  assert.deepEqual(await ask(page, `[${part}.ariaLabel, ...[...${part}.querySelectorAll("[role=group]")].map((g) => g.ariaLabel)]`), ["Geteilt", office, bills]);
  // The initials of the owner, and the mark for what is shared.
  assert.deepEqual(await ask(page, `[...${part}.querySelectorAll("[role=group]")].map((g) => [g.innerText[0], !!g.querySelector("button[title] svg")])`), [["A", true], ["T", true]]);
  // Until its folders are there, the name only opens and closes the row, as the arrow does.
  await until(page, `button("Ordner von ${office}")`);
  await click(page, office);
  await until(page, `${path("/mailbox/800")} && ${there(8001, 8002)} && current(folders()) === "Choir office"`);
  assert.equal(await ask(page, "!!button('Posteingang teilen')"), false); // it is not Robin's to share
  // Its folders show below it, and then the open one is chosen there.
  const names = (label) => ask(page, `[...folders().querySelectorAll('[role=group][aria-label="${label}"] span[title]')].map((s) => s.title).filter((t) => t !== "Nur lesen")`);
  await click(page, `Ordner von ${office}`);
  await until(page, "current(folders()) === 'Posteingang'");
  assert.deepEqual(await names(office), ["Posteingang", "Entwürfe", "Gesendet", "Spam", "Papierkorb"]);

  await click(page, bills);
  await until(page, `${path("/mailbox/900")} && ${there(9001)} && current(folders()) === "Bills"`);
  await click(page, `Ordner von ${bills}`);
  await until(page, `document.querySelectorAll('[role=group][aria-label="${bills}"] [aria-current=page]').length === 1 && button('Ordner von ${bills}').ariaExpanded === "true"`);
  assert.deepEqual(await names(bills), ["Bills"]);
}, mail);

inBrowser("what is only to be read offers no changes, and says why", "/mailbox/900/m/9001", wide, async (page, api) => {
  await until(page, `heading() === "Bill for December"`);
  await until(page, `document.querySelector("main [title='${bills}']")`);
  assert.deepEqual(await ask(page, `["Archivieren", "Löschen", "Spam"].map((n) => !!all("main button").find((b) => b.ariaLabel === n))`), [false, false, false]);
  await page.press("e");
  await until(page, `${notice}.includes("Das ist nur zum Lesen mit dir geteilt.")`);
  assert.equal(api.asked.some((a) => a.startsWith("POST /messages/actions")), false);
}, mail);

inBrowser("deleting in a shared account, and taking it back", "/mailbox/800", wide, async (page, api) => {
  await until(page, there(8001, 8002));
  await openRow(page, 8001);
  await until(page, `heading() === "Rehearsal on Thursday"`);
  await page.press("#");
  await until(page, `${notice}?.includes("Papierkorb") && !${row(8001)}`);
  await click(page, "Rückgängig");
  await until(page, there(8001));
  const moves = api.asked.filter((a) => a.startsWith("POST /messages/actions")).map((a) => JSON.parse(a.slice("POST /messages/actions ".length)));
  assert.deepEqual(moves.map((m) => [m.action, m.mailboxId]), [["trash", undefined], ["move", 800]]);
}, mail);

inBrowser("an answer is written from one's own address", "/mailbox/800/m/8001", wide, async (page, api) => {
  await until(page, "button('Antworten') && !button('Antworten').disabled");
  await click(page, "Antworten");
  await until(page, `document.activeElement === ${field}`);
  assert.equal(api.drafts.at(-1).accountId, 1);
  assert.equal(await ask(page, `[...document.querySelectorAll("[data-compose] option")].some((o) => /anna|choir/i.test(o.text))`), false);
}, mail);

inBrowser("someone without an account can read, but not answer", "/mailbox/800/m/8001", wide, async (page) => {
  await until(page, `heading() === "Rehearsal on Thursday" && button('Antworten') && !button('Antworten').disabled`);
  await click(page, "Antworten");
  await until(page, `${notice}?.includes("Du hast kein eigenes Mailkonto")`);
}, { ...mail, accounts: 0 });

inBrowser("the share is among all inboxes if one wants that", "/settings/shared", wide, async (page) => {
  const box = (text) => `[...document.querySelectorAll("[role=group][aria-label='${office}'] label")].find((l) => l.innerText.includes(${JSON.stringify(text)}))?.querySelector("input")`;
  await until(page, box("In allen Posteingängen"));
  // A folder that is no inbox has no such switches.
  assert.equal(await ask(page, `document.querySelectorAll("[role=group]").length`), 1);
  await ask(page, `${box("In allen Posteingängen")}.click()`);
  await until(page, `${box("In allen Posteingängen")}.checked && !${box("benachrichtigen")}.checked`);
  await click(page, "Mail");
  await until(page, `${path("/")} && ${there(8001, 1001)}`);
  await until(page, `${row(8001)}.innerHTML.includes("${office}")`); // whose it is
  assert.ok(await ask(page, `${row(8001)}.innerText.includes("anna")`));
  await until(page, `folders().innerText.includes("anna")`);
}, mail);

inBrowser("hidden shares are gone from the mail", "/settings/shared", wide, async (page) => {
  const show = `document.querySelector("input[aria-label='Choir office von anna anzeigen']")`;
  await until(page, show);
  await ask(page, `${show}.click()`);
  await click(page, "Mail");
  await until(page, `!button(${JSON.stringify(office)}) && button(${JSON.stringify(bills)})`);
}, mail);

inBrowser("a share that ends while its folder is open", "/mailbox/800/m/8001", wide, async (page, api) => {
  await until(page, `heading() === "Rehearsal on Thursday" && button(${JSON.stringify(office)})`);
  api.share([]);
  await until(page, `${main}.includes("anna teilt diesen Ordner nicht mehr mit dir")`);
  await until(page, `!button(${JSON.stringify(office)})`);
}, mail);

inBrowser("the owner has to connect the account again", "/mailbox/800", wide, async (page, api) => {
  await until(page, there(8001));
  api.share(api.received().map((r) => (r.id === 2 ? { ...r, state: "stopped" } : r)));
  await until(page, `folders().innerText.includes("anna muss dieses Konto neu verbinden.")`);
  await until(page, `button("Mail").ariaLabel.includes("Problem mit ${office}")`);
}, mail);

inBrowser("the search finds shared mail and says whose it is", "/search", wide, async (page) => {
  await until(page, "document.querySelector('[data-list] input')");
  await ask(page, "document.querySelector('[data-list] input').focus()");
  await page.type("rehearsal");
  await until(page, there(8001));
  assert.ok(await ask(page, `${row(8001)}.innerText.includes("anna · Posteingang")`));
}, mail);

inBrowser("on phones, the shares are in the drawer", "/", phone, async (page) => {
  await click(page, "Menü");
  const name = `${drawer}?.querySelector("[role=group][aria-label='${office}'] button[title^='Choir']:enabled")`;
  await until(page, name); // once its folders are known
  const small = `[...${drawer}.querySelectorAll("button")].filter((b) => b.getBoundingClientRect().height < 48).map((b) => b.outerHTML.slice(0, 120))`;
  assert.deepEqual(await ask(page, small), []);
  await ask(page, `${name}.click()`);
  await until(page, `${path("/mailbox/800")} && !${drawer} && ${there(8001)}`);
  assert.deepEqual(await ask(page, tooSmall(48)), []);
  assert.ok(await ask(page, `document.querySelector("[data-bar]").innerText.includes("Geteilt von anna")`));
  await openRow(page, 8001);
  await until(page, `document.querySelector("header [title='${office}']")`);
  assert.equal(await ask(page, "document.documentElement.scrollWidth <= innerWidth"), true);
}, mail);
});
