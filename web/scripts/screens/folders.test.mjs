// Folders, emptying, and what is not junk, in a real browser with a made-up API. See browser.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, drawer, inBrowser, phone, until, wide } from "../browser.mjs";
import { notice, path } from "../writing.mjs";

const dialog = "[...document.querySelectorAll('dialog[open]')].at(-1)";
const said = (text) => `${dialog}?.innerText.includes(${JSON.stringify(text)})`;
const inDialog = (page, name) => ask(page, `[...${dialog}.querySelectorAll("button")].find((b) => b.innerText.trim() === ${JSON.stringify(name)}).click()`);
const names = `[...document.querySelectorAll("nav[aria-label=Ordner] section button[aria-label^='Mehr zu'], dialog [aria-label^='Mehr zu']")].map((b) => b.ariaLabel.slice(8))`;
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
  await until(page, "document.querySelector('[aria-label^=\"Mehr zu\"]')");
  const name = await ask(page, `${names}.find((n) => !["Spam", "Papierkorb"].includes(n))`);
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
  // It asks again, for the second one.
  while (left(105) > 0) {
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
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
  await ask(page, "[...document.querySelectorAll('[role=menuitem]')].find((i) => i.innerText.trim() === 'Verschieben').click()");
  await until(page, said("Neuer Ordner"));
  await inDialog(page, "Neuer Ordner");
  await write(page, "Chor");
  await page.press("Enter");
  await until(page, `${notice}?.includes("nach „Chor“ verschoben")`);
  const folder = api.mailboxes.find((b) => b.name === "Chor");
  assert.ok(api.messages.some((m) => m.mailboxId === folder.id));
});

inBrowser("read-only accounts and shared folders offer none of it", "/mailbox/105", wide, async (page) => {
  await until(page, "folders()?.innerText.includes('Papierkorb')");
  assert.equal(await ask(page, `!!button("Leeren") || !!button("Neuer Ordner") || ${names}.length > 0`), false);
  await click(page, "Choir office, geteilt von anna");
  await until(page, path("/mailbox/800"));
  await until(page, "folders()?.innerText.includes('Geteilt von anna')");
  assert.equal(await ask(page, `!!button("Leeren") || !!button("Neuer Ordner") || ${names}.length > 0`), false);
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
});
