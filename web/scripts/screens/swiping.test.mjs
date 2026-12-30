// Moving messages aside with a finger, to what can be done with them, in a real browser with a made-up API. See
// browser.mjs. From where on a row stays open is tested in swiping.test.ts.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, happens, inBrowser, phone, until } from "../browser.mjs";
import { at, sent } from "../settings.mjs";
import { notice } from "../writing.mjs";

const rows = "document.querySelectorAll('[data-list] li[data-message]').length > 3";
const message = (id) => `document.querySelector('[data-list] li[data-message="${id}"]')`;
const actions = (api) => sent(api, "POST /messages/actions");
const first = (page, n) => ask(page, `all("[data-list] li[data-message]").slice(0, ${n}).map((li) => Number(li.dataset.message))`);
const offered = "[...document.querySelectorAll('[data-swiped]:not([inert]) button')].filter(visible).map((b) => b.innerText).join()";
const none = "!document.querySelector('[data-swiped]')";
/** Moves the row of a message aside, from where a finger would begin. */
const aside = async (page, id, by) => {
  const y = await ask(page, `(() => { const r = ${message(id)}.getBoundingClientRect(); return r.y + r.height / 2; })()`);
  const x = by < 0 ? 350 : 60;
  await page.swipe([x, y], [x + by, y + 4]);
};
/** With a finger, right after the row has moved. */
const choose = async (page, name) => page.fingers([await ask(page, `(() => { const r = [...document.querySelectorAll("[data-swiped] button")].find((b) => b.innerText === "${name}").getBoundingClientRect(); return [r.x + r.width / 2, r.y + r.height / 2]; })()`)], []);
const tap = async (page, id) => page.fingers([await ask(page, `(() => { const r = ${message(id)}.getBoundingClientRect(); return [r.x + 40, r.y + 40]; })()`)], []);

describe("swiping", { concurrency: 4 }, () => {
inBrowser("to the left: archive and delete, which can be undone", "/mailbox/100", phone, async (page, api) => {
  await until(page, rows);
  const [one, two] = await first(page, 2);
  await aside(page, one, -120);
  await until(page, `${offered} === "Archivieren,Löschen"`);
  assert.deepEqual(actions(api), []);
  await choose(page, "Archivieren");
  await until(page, `!${message(one)} && ${notice}?.startsWith("Nachricht archiviert")`);
  await aside(page, two, -120);
  await until(page, `${offered} === "Archivieren,Löschen"`);
  await choose(page, "Löschen");
  await until(page, `!${message(two)} && ${notice}?.startsWith("Nachricht in den Papierkorb")`);
  await happens(() => actions(api).length === 2);
  assert.deepEqual(actions(api).map((a) => [a.ids, a.action]), [[[one], "archive"], [[two], "trash"]]);
  await ask(page, "[...document.querySelectorAll('[role=status].fixed button')].find((b) => b.innerText === 'Rückgängig').click()");
  await until(page, message(two));
  assert.equal(await ask(page, "location.pathname"), "/mailbox/100"); // nothing was opened
});

inBrowser("to the right: read and star, and what they do is taken back there, too", "/mailbox/100", phone, async (page, api) => {
  await until(page, rows);
  const [, two] = await first(page, 2);
  const unread = `${message(two)}.innerText.includes("Ungelesen:")`;
  await until(page, unread);
  await aside(page, two, 120);
  await until(page, `${offered} === "Gelesen,Stern"`);
  await choose(page, "Gelesen");
  await until(page, `!${unread} && ${none}`);
  await aside(page, two, 120);
  await until(page, `${offered} === "Ungelesen,Stern"`);
  await choose(page, "Stern");
  await until(page, none);
  await aside(page, two, 120);
  await until(page, `${offered} === "Ungelesen,Kein Stern"`);
  await happens(() => actions(api).length === 2);
  assert.deepEqual(actions(api).map((a) => [a.ids, a.action]), [[[two], "seen"], [[two], "flag"]]);
});

inBrowser("far on, the outermost one happens at once", "/mailbox/100", phone, async (page, api) => {
  await until(page, rows);
  const [one, two] = await first(page, 2);
  await aside(page, two, 290);
  await until(page, `!${message(two)}.innerText.includes("Ungelesen:") && ${none}`);
  await aside(page, one, -290);
  await until(page, `!${message(one)} && ${notice}?.startsWith("Nachricht in den Papierkorb")`);
  await happens(() => actions(api).length === 2);
  assert.deepEqual(actions(api).map((a) => a.action), ["seen", "trash"]);
});

inBrowser("anything else closes it, and opens nothing", "/mailbox/100", phone, async (page, api) => {
  await until(page, rows);
  const [one, two, three] = await first(page, 3);
  const open = async (id) => {
    await aside(page, id, -120);
    await until(page, `${offered} === "Archivieren,Löschen" && ${message(id)}.querySelector("[data-swiped]")`);
  };
  await open(one);
  await tap(page, one);
  await until(page, none);
  await open(two);
  await tap(page, three);
  await until(page, none);
  // Another one takes its place.
  await open(one);
  await open(two);
  assert.equal(await ask(page, "document.querySelectorAll('[data-swiped]:not([inert])').length"), 1);
  await aside(page, two, 100); // back
  await until(page, "!document.querySelector('[data-swiped]:not([inert])')");
  assert.equal(await ask(page, "location.pathname"), "/mailbox/100");
  assert.deepEqual(actions(api), []);
  // After all that, a tap opens a message as before, also right after.
  await tap(page, three);
  await until(page, at(`/mailbox/100/m/${three}`));
});

inBrowser("scrolling closes it", "/mailbox/100", phone, async (page) => {
  await until(page, rows);
  const [one] = await first(page, 1);
  await aside(page, one, -120);
  await until(page, `${offered} === "Archivieren,Löschen"`);
  await page.swipe([200, 700], [200, 500]);
  await until(page, `${none} && document.querySelector("[data-list] ul").parentElement.scrollTop > 0`);
  assert.equal(await ask(page, "location.pathname"), "/mailbox/100");
});

inBrowser("a short way, or one from the left edge, does nothing", "/mailbox/100", phone, async (page) => {
  await until(page, rows);
  const [one] = await first(page, 1);
  await aside(page, one, -50);
  await until(page, none);
  const y = await ask(page, `${message(one)}.getBoundingClientRect().y + 40`);
  await page.swipe([10, y], [200, y]);
  await until(page, none);
  assert.equal(await ask(page, "location.pathname"), "/mailbox/100");
});

inBrowser("while messages are selected, no row moves", "/mailbox/100", phone, async (page) => {
  await until(page, rows);
  const [one] = await first(page, 1);
  await ask(page, "button('Auswählen').click()");
  await until(page, `${message(one)}.querySelector("input")`);
  await aside(page, one, -120);
  assert.equal(await ask(page, none), true);
});

inBrowser("in the junk folder and in the archive, there is what makes sense there", "/mailbox/104", phone, async (page) => {
  await until(page, "document.querySelector('[data-list] li[data-message]')");
  const [junk] = await first(page, 1);
  await aside(page, junk, -120);
  await until(page, `${offered} === "Kein Spam,Löschen"`);
});

inBrowser("in an account that is only read, nothing can be deleted", "/mailbox/100", phone, async (page) => {
  await until(page, rows);
  const [, two] = await first(page, 2);
  await aside(page, two, -120);
  await until(page, none);
  await aside(page, two, 120);
  await until(page, `${offered} === "Gelesen"`);
}, { readOnly: [1] });
});
