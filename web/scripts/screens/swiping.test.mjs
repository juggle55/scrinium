// Moving messages aside with a finger, to what can be done with them, in a real browser with a made-up API. See
// browser.mjs. From where on a row stays open is tested in swiping.test.ts.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, drawer, happens, inBrowser, phone, until } from "../browser.mjs";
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

// --- the menu -------------------------------------------------------------------

const list = `${drawer}?.querySelector("nav")`;
const openMenu = async (page) => {
  await until(page, `${rows} && all("[data-menu]")[0]`);
  await ask(page, "all('[data-menu]')[0].click()");
  await until(page, `${drawer} && ${drawer}.getBoundingClientRect().x >= 0`);
};
const moved = "document.querySelector('dialog[open]').style.transform";
/** Slowly, so that only the way counts. */
const slowly = async (page, ...places) => {
  for (const place of places) {
    await page.fingers(place === null ? [] : [place]);
    await new Promise((resolve) => setTimeout(resolve, 60));
  }
};

for (const [what, size, from] of [["over the folders", phone, 250], ["next to it", phone, 370], ["on a tablet", { width: 820, height: 1000, finger: true }, 300]]) {
  inBrowser(`the menu closes to the left, from ${what}`, "/mailbox/100", size, async (page) => {
    const steps = await ask(page, "history.length");
    await openMenu(page);
    await page.fingers([[from, 300]], [[from - 20, 302]], [[from - 60, 304]]);
    await until(page, `${moved} === "translateX(-60px)"`); // it follows
    await slowly(page, [from - 150, 305], [from - 150, 305], [from - 150, 305], null);
    await until(page, `!${drawer}`);
    // Nothing was chosen, and it is no step to go back to.
    assert.equal(await ask(page, "location.pathname"), "/mailbox/100");
    assert.ok((await ask(page, "history.length")) <= steps + 1);
    await openMenu(page); // and it can be opened again
  });
}

inBrowser("a short way to the left leaves the menu open, and a fast one closes it", "/mailbox/100", phone, async (page) => {
  await openMenu(page);
  await slowly(page, [250, 300], [230, 300], [190, 300], [190, 300], [190, 300], null);
  await until(page, `${moved} === ""`);
  assert.equal(await ask(page, `!!${drawer}`), true);
  await page.flick([250, 300], [180, 302], 120);
  await until(page, `!${drawer}`);
  // The same way in more time is not fast.
  await openMenu(page);
  await page.flick([250, 300], [180, 302], 600);
  await until(page, `${moved} === ""`);
  assert.equal(await ask(page, `!!${drawer}`), true);
});

inBrowser("in the open menu, a finger still scrolls", "/mailbox/100", { width: 390, height: 500 }, async (page) => {
  await openMenu(page);
  await page.swipe([150, 400], [140, 250]);
  await until(page, `${list}.scrollTop > 0`);
  assert.equal(await ask(page, moved), "");
  await page.swipe([100, 300], [250, 305]); // to the right
  assert.equal(await ask(page, `!!${drawer} && ${moved} === ""`), true);
});

// On a page of its own: after scrolling, browsers take a tap for the end of that.
inBrowser("in the open menu, a tap still chooses", "/mailbox/100", phone, async (page) => {
  await openMenu(page);
  const at = await ask(page, `(() => { const r = [...${list}.querySelectorAll("span[title]")].find((s) => s.title === "Archiv").getBoundingClientRect(); return [r.x + 20, r.y + 8]; })()`);
  await page.fingers([at], []);
  await until(page, `!${drawer} && location.pathname === "/all/archive"`);
});
});
