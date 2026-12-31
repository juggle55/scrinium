// Folders, emptying, and what is not junk, in a real browser with a made-up API. See browser.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, drawer, happens, inBrowser, phone, quiet, until, wide } from "../browser.mjs";
import { notice, path } from "../writing.mjs";

const dialog = "[...document.querySelectorAll('dialog[open]')].at(-1)";
const said = (text) => `${dialog}?.innerText.includes(${JSON.stringify(text)})`;
const inDialog = (page, name) => ask(page, `[...${dialog}.querySelectorAll("button")].find((b) => b.innerText.trim() === ${JSON.stringify(name)}).click()`);
const markAll = "Alles als gelesen";
const names = `[...document.querySelectorAll("nav[aria-label=Ordner] button[aria-label^='Mehr zu'], dialog button[aria-label^='Mehr zu']")].map((b) => b.ariaLabel.slice(8))`;
const has = (name, yes = true) => `${names}.includes(${JSON.stringify(name)}) === ${yes}`;
const calls = (api, start) => api.asked.filter((a) => a.startsWith(start));
/** Opens the menu of a folder, and picks something. */
const pick = async (page, folder, what) => {
  await until(page, has(folder));
  await ask(page, `document.querySelector(${JSON.stringify(`[aria-label="Mehr zu ${folder}"][aria-haspopup]`)}).click()`);
  await until(page, "document.querySelector('[role=menu]')");
  await ask(page, `[...document.querySelectorAll("[role=menuitem]")].find((i) => i.innerText.trim() === ${JSON.stringify(what)}).click()`);
};
const write = async (page, text) => {
  await until(page, `${dialog}?.querySelector("input")`);
  await ask(page, `${dialog}.querySelector("input").select()`);
  await page.type(text);
};

describe("folders", { concurrency: 4 }, () => {
inBrowser("a folder is created, renamed and moved, and each can be taken back", "/mailbox/100", wide, async (page, api) => {
  await click(page, "Neuer Ordner");
  await until(page, said("Liegt in"));
  await write(page, "Reisen");
  await page.press("Enter");
  await until(page, `${notice}?.includes("Ordner „Reisen“ angelegt") && ${has("Reisen")}`);
  await click(page, "Rückgängig");
  await until(page, `${notice}?.includes("Rückgängig gemacht") && ${has("Reisen", false)}`);
  assert.equal(calls(api, "DELETE /mailboxes/").length, 1);

  await click(page, "Neuer Ordner");
  await write(page, "Reisen");
  await page.press("Enter");
  await until(page, has("Reisen"));
  await pick(page, "Reisen", "Name oder Ort ändern");
  await write(page, "Urlaub");
  // Not inside of itself, nor in the trash.
  const options = await ask(page, `[...${dialog}.querySelectorAll("option")].map((o) => o.innerText)`);
  assert.ok(options[0] === "Ganz oben" && options.includes("Archiv") && !options.some((o) => ["Reisen", "Papierkorb", "Spam", "Posteingang"].includes(o)), String(options));
  await page.press("Enter");
  await until(page, `${notice}?.includes("In „Urlaub“ umbenannt") && ${has("Urlaub")}`);
  await click(page, "Rückgängig");
  await until(page, `${has("Reisen")} && ${has("Urlaub", false)}`);

  // One that exists: the dialog stays, and says why.
  await click(page, "Neuer Ordner");
  await write(page, "Reisen");
  await page.press("Enter");
  await until(page, `${dialog}.querySelector("[role=alert]")`);
  await page.press("Escape");
  await until(page, `!${dialog}`);
});

inBrowser("deleting the open folder says what happens, and goes on in the inbox", "/mailbox/100", wide, async (page, api) => {
  await click(page, "Neuer Ordner");
  await write(page, "Reisen");
  await page.press("Enter");
  await until(page, has("Reisen"));
  // Move three messages there, which takes two requests to get out again.
  const { id } = api.mailboxes.find((b) => b.name === "Reisen");
  api.shares.set(`mailbox/${id}`, [{ id: 2, name: "anna", permission: "read", locked: false }]);
  const moved = api.messages.filter((m) => m.mailboxId === 100).slice(0, 3);
  moved.forEach((m) => (m.mailboxId = id));
  await click(page, "Reisen");
  await until(page, `${path(`/mailbox/${id}`)} && subjects().length > 0`);
  await pick(page, "Reisen", "Ordner löschen");
  await until(page, said("Seine 3 Nachrichten kommen in den Papierkorb."));
  assert.ok(await ask(page, said("Er ist mit anna geteilt")));
  await inDialog(page, "Ordner löschen");
  await until(page, `${notice}?.includes("Ordner „Reisen“ gelöscht") && ${path("/mailbox/100")} && ${has("Reisen", false)}`);
  assert.equal(calls(api, "DELETE /mailboxes/").length, 2);
  assert.ok(moved.every((m) => m.mailboxId === 105));
}, { partSize: 2 });

inBrowser("a folder of Gmail only loses its label", "/mailbox/150", wide, async (page) => {
  const own = `${names}.find((n) => !/^(Posteing[aä]nge?|Entwürfe|Gesendet|Archiv|Spam|Papierkorb|Markiert)$/.test(n))`;
  await until(page, own);
  const name = await ask(page, own);
  await pick(page, name, "Ordner löschen");
  await until(page, said("in „Alle Nachrichten“"));
}, { google: [1] });

inBrowser("the trash of all accounts is emptied, in parts, and what arrives meanwhile stays", "/all/trash", wide, async (page, api) => {
  await until(page, "button('Leeren')");
  for (const [i, m] of api.messages.filter((m) => m.mailboxId === 100).slice(0, 5).entries()) {
    m.mailboxId = i < 3 ? 105 : 205;
  }
  const before = api.messages.filter((m) => [105, 205, 304].includes(m.mailboxId)).length;
  await click(page, "Leeren");
  await until(page, said(`${before} Nachrichten werden endgültig gelöscht.`));
  assert.ok(await ask(page, said("Das lässt sich nicht rückgängig machen.")));
  const late = { ...api.messages[0], id: 99_999, mailboxId: 105 };
  api.messages.push(late);
  await inDialog(page, "Leeren");
  await until(page, `${notice}?.includes("${before} Nachrichten gelöscht") && !${dialog}`);
  assert.deepEqual(api.messages.filter((m) => [105, 205, 304].includes(m.mailboxId)), [late]);
  assert.ok(calls(api, "POST /mailboxes/").length >= 3);
}, { partSize: 2 });

inBrowser("the junk folder asks before other messages go, too", "/mailbox/104", wide, async (page, api) => {
  api.messages.filter((m) => m.mailboxId === 100).slice(0, 2).forEach((m) => (m.mailboxId = 104));
  await click(page, "Leeren");
  await until(page, said("endgültig gelöscht"));
  await inDialog(page, "Leeren");
  await until(page, said("Wenn du fortfährst"));
  await inDialog(page, "Fortfahren");
  await until(page, `!${dialog}`);
  assert.deepEqual(calls(api, "POST /mailboxes/").map((c) => JSON.parse(c.slice(c.indexOf("{"))).allowExpunge), [false, true]);
  assert.equal(api.messages.some((m) => m.mailboxId === 104), false);
}, { othersDeleted: true });

inBrowser("agreeing for one trash is not agreeing for the next", "/all/trash", wide, async (page, api) => {
  await until(page, "button('Leeren')");
  for (const [i, m] of api.messages.filter((m) => m.mailboxId === 100).slice(0, 4).entries()) {
    m.mailboxId = i < 2 ? 105 : 205;
  }
  const left = (id) => api.messages.filter((m) => m.mailboxId === id).length;
  await click(page, "Leeren");
  await until(page, said("endgültig gelöscht"));
  await inDialog(page, "Leeren");
  await until(page, said("Wenn du fortfährst"));
  await inDialog(page, "Fortfahren");
  // It asks again, for the second one. The page can show the first question for a moment longer.
  await happens(() => api.asked.some((a) => a.startsWith("POST /mailboxes/205/empty")));
  assert.equal(left(105), 0);
  await quiet(api);
  await until(page, said("Wenn du fortfährst"));
  assert.ok(left(205) > 0);
  await inDialog(page, "Fortfahren");
  while (left(205) > 0) {
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}, { othersDeleted: true });

inBrowser("in the junk folder, the same key says that something is not junk", "/mailbox/100", wide, async (page, api) => {
  await until(page, "document.querySelector('li[data-message=\"1002\"]')");
  await ask(page, "document.querySelector('li[data-message=\"1002\"] button').click()");
  await until(page, "all('main button').some((b) => b.ariaLabel === 'In den Spam-Ordner')");
  await page.press("!");
  await until(page, `${notice}?.includes("in den Spam-Ordner verschoben")`);
  await click(page, "Spam");
  await until(page, "document.querySelector('li[data-message=\"1002\"]')");
  await ask(page, "document.querySelector('li[data-message=\"1002\"] button').click()");
  await until(page, "all('main button').some((b) => b.ariaLabel === 'Kein Spam') && !all('main button').some((b) => b.ariaLabel === 'In den Spam-Ordner')");
  await page.press("!");
  await until(page, `${notice}?.includes("in den Posteingang verschoben")`);
  const message = api.messages.find((m) => m.id === 1002);
  assert.equal(message.mailboxId, 100);
  await click(page, "Rückgängig");
  await until(page, "document.querySelector('li[data-message=\"1002\"]')");
  assert.equal(message.mailboxId, 104);
});

inBrowser("a message is moved to a new folder", "/mailbox/100/m/1001", wide, async (page, api) => {
  await until(page, "document.querySelector('main [aria-haspopup=menu]')");
  await ask(page, "[...document.querySelectorAll('main [aria-haspopup=menu]')].at(-1).click()");
  await until(page, "document.querySelector('[role=menu]')");
  await ask(page, "[...document.querySelectorAll('[role=menuitem]')].find((i) => i.innerText.trim().split('\\n')[0] === 'Verschieben').click()");
  await until(page, said("Neuer Ordner"));
  await inDialog(page, "Neuer Ordner");
  await write(page, "Chor");
  await page.press("Enter");
  await until(page, `${notice}?.includes("nach „Chor“ verschoben")`);
  const folder = api.mailboxes.find((b) => b.name === "Chor");
  assert.ok(api.messages.some((m) => m.mailboxId === folder.id));
});

inBrowser("read-only accounts and shared folders can only be marked as read", "/mailbox/105", wide, async (page) => {
  /** What the menu of a folder offers. */
  const offers = async (folder) => {
    await until(page, has(folder));
    await ask(page, `document.querySelector(${JSON.stringify(`[aria-label="Mehr zu ${folder}"][aria-haspopup]`)}).click()`);
    await until(page, "document.querySelector('[role=menu]')");
    const items = await ask(page, "[...document.querySelectorAll('[role=menuitem]')].map((i) => i.innerText.trim())");
    await page.press("Escape");
    await until(page, "!document.querySelector('[role=menu]')");
    return items;
  };
  assert.deepEqual(await offers("Papierkorb"), [markAll]);
  assert.equal(await ask(page, `!!button("Leeren") || !!button("Neuer Ordner")`), false);
  await click(page, "Ordner von Personal"); // closes them
  await click(page, "Ordner von Choir office, geteilt von anna");
  assert.deepEqual(await offers("Papierkorb"), [markAll]);
  assert.equal(await ask(page, `!!button("Leeren") || !!button("Neuer Ordner")`), false);
}, { readOnly: [1], sharedMail: true });

inBrowser("on phones, the drawer has the menus", "/mailbox/100", phone, async (page) => {
  await until(page, "document.querySelector('[data-menu]')");
  await ask(page, "all('[data-menu]')[0].click()");
  await until(page, drawer);
  await click(page, "Neuer Ordner");
  await write(page, "Reisen");
  await page.press("Enter");
  await until(page, `${notice}?.includes("angelegt")`);
  await until(page, `!document.querySelector("dialog[open] input")`);
  await until(page, has("Reisen"));
  // The menu can be seen without a mouse.
  assert.equal(await ask(page, `getComputedStyle(document.querySelector("[aria-label='Mehr zu Reisen']").closest("div").parentElement).opacity`), "1");
});

const unreadIn = (api, ...ids) => api.messages.filter((m) => ids.includes(m.mailboxId) && !m.seen).map((m) => m.id).sort();

inBrowser("everything in a folder is marked as read, and only that is taken back", "/mailbox/100", wide, async (page, api) => {
  await until(page, "subjects().length > 0");
  const before = unreadIn(api, 100);
  const elsewhere = unreadIn(api, 200);
  assert.ok(before.length > 1 && elsewhere.length > 0, `${before} ${elsewhere}`);
  await pick(page, "Posteingang", markAll);
  await until(page, `${notice}?.includes("${before.length} Nachrichten als gelesen markiert") && button("Rückgängig")`);
  assert.deepEqual([unreadIn(api, 100), unreadIn(api, 200)], [[], elsewhere]);
  await click(page, "Rückgängig");
  await until(page, `${notice}?.includes("${before.length} Nachrichten wieder ungelesen")`);
  assert.deepEqual(unreadIn(api, 100), before);
}, { partSize: 1 });

inBrowser("the inboxes of all accounts are marked together, each up to what was there", "/", wide, async (page, api) => {
  await until(page, "subjects().length > 0");
  const all = unreadIn(api, 100, 200, 300);
  await pick(page, "Posteingänge", markAll);
  await until(page, `${notice}?.includes("${all.length} Nachrichten als gelesen markiert") && button("Rückgängig")`);
  assert.deepEqual(unreadIn(api, 100, 200, 300), []);
  // Each folder begins without a limit, and goes on with the one it got.
  const limits = calls(api, "POST /mailboxes/100/seen").map((c) => JSON.parse(c.slice(c.indexOf("{"))).uidNext);
  assert.ok(limits.length > 1 && limits[0] === 0 && limits.slice(1).every((l) => l > 0 && l === limits[1]), String(limits));
  // The arrow and the menu are both there, next to each other.
  await pick(page, "Posteingänge", markAll);
  await until(page, `${notice}?.includes("Hier ist nichts ungelesen")`);
}, { partSize: 1 });

let answers = 0;
inBrowser("if the server gives up halfway, it says how many are left", "/mailbox/100", wide, async (page, api) => {
  await until(page, "subjects().length > 0");
  const before = unreadIn(api, 100);
  await pick(page, "Posteingang", markAll);
  await until(page, `${notice}?.includes("Nachricht als gelesen markiert.") && ${notice}.includes("noch übrig")`);
  assert.equal(unreadIn(api, 100).length, before.length - 1);
  await click(page, "Rückgängig");
  await until(page, `${notice}?.includes("wieder ungelesen")`);
  assert.deepEqual(unreadIn(api, 100), before);
}, { partSize: 1, failing: { includes: (asked) => asked === "POST /mailboxes/100/seen" && ++answers > 1 } });

inBrowser("a folder that can only be read has nothing else in its menu", "/mailbox/900", wide, async (page, api) => {
  await until(page, "subjects().length > 0");
  api.messages.filter((m) => m.mailboxId === 900).forEach((m) => (m.seen = false));
  await click(page, "Ordner von Bills, geteilt von tom");
  const menu = `document.querySelector("[role=group][aria-label^='Bills'] [aria-label='Mehr zu Bills'][aria-haspopup]")`;
  await until(page, menu);
  await ask(page, `${menu}.click()`);
  await until(page, "document.querySelector('[role=menu]')");
  assert.deepEqual(await ask(page, `[...document.querySelectorAll("[role=menuitem]")].map((i) => i.innerText.trim())`), [markAll]);
  await ask(page, "document.querySelector('[role=menuitem]').click()");
  await until(page, `${notice}?.includes("als gelesen markiert")`);
  assert.deepEqual(unreadIn(api, 900), []);
}, { sharedMail: true });

inBrowser("a finger finds the menu of the inbox", "/", phone, async (page) => {
  await until(page, "document.querySelector('[data-menu]')");
  await ask(page, "all('[data-menu]')[0].click()");
  await until(page, drawer);
  await pick(page, "Posteingänge", markAll);
  await until(page, `${notice}?.includes("als gelesen markiert")`);
});
});
