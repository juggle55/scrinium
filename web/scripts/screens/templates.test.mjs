// Templates, in a real browser with a made-up API. See browser.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, inBrowser, phone, until, wide } from "../browser.mjs";
import { answer, field, never, notice } from "../writing.mjs";

const editor = "document.querySelector('[data-editor]')";
const dialog = "document.querySelector('dialog[open]')";
const subject = "document.querySelector('[data-compose] input[aria-label=Betreff]')";
const bold = (text) => [{ kind: "text", spans: [{ text, bold: true }] }];
const two = () => [
  { id: 1, name: "Danke", subject: "Vielen Dank", text: "Danke!\nBis bald", rich: null },
  { id: 2, name: "Einladung", subject: "", text: "*Kommt alle*", rich: bold("Kommt alle") },
];
/** Opens the menu of the form, and picks something. */
const pick = async (page, what) => {
  await until(page, "document.querySelector('[data-compose] [aria-haspopup=menu][aria-label=Mehr]')");
  await ask(page, "document.querySelector('[data-compose] [aria-haspopup=menu][aria-label=Mehr]').click()");
  await until(page, "document.querySelector('[role=menu]')");
  await ask(page, `[...document.querySelectorAll("[role=menuitem]")].find((i) => i.innerText.trim() === ${JSON.stringify(what)}).click()`);
};
const choose = async (page, name) => {
  await until(page, `${dialog}?.innerText.includes(${JSON.stringify(name)})`);
  await ask(page, `[...${dialog}.querySelectorAll("li button")].find((b) => b.innerText.startsWith(${JSON.stringify(name)})).click()`);
  await until(page, `!${dialog}`);
};

describe("templates", { concurrency: 4 }, () => {
inBrowser("in an answer: where the cursor is, and nothing that was written goes", "/mailbox/100/m/1001", { ...wide, ...never }, async (page) => {
  await answer(page, { type: "" });
  const before = await ask(page, `${field}.value`);
  const about = await ask(page, `${subject}.value`);
  await page.type("ab");
  await ask(page, `${field}.setSelectionRange(0, 1)`);
  await pick(page, "Vorlage einfügen");
  await choose(page, "Danke");
  await until(page, `${field}.value === ${JSON.stringify("aDanke!\nBis baldb")} + ${JSON.stringify(before)} && document.activeElement === ${field} && ${field}.selectionStart === 16`);
  assert.equal(await ask(page, `${subject}.value`), about); // it has one already
  // Formatting gets lost in a plain message.
  await pick(page, "Vorlage einfügen");
  await choose(page, "Einladung");
  await until(page, `${field}.value.startsWith("aDanke!\\nBis bald*Kommt alle*b")`);
}, { templates: two() });

inBrowser("in formatted text, with undo", "/mailbox/100", { ...wide, ...never }, async (page) => {
  await until(page, "button('Neue Nachricht')");
  await click(page, "Neue Nachricht");
  await until(page, editor);
  await page.run(`${editor}.focus()`);
  await page.type("Hello ");
  await pick(page, "Vorlage einfügen");
  await choose(page, "Einladung");
  await until(page, `${editor}.children[0].innerText === "Hello Kommt alle" && ${editor}.querySelector("strong").innerText === "Kommt alle" && document.activeElement === ${editor}`);
  await page.press("z", { ctrl: true });
  await until(page, `${editor}.children[0].innerText.trim() === "Hello"`);
}, { templates: two(), formatting: true });

inBrowser("a new message can start with one", "/mailbox/100", { ...wide, ...never }, async (page) => {
  await until(page, "button('Neue Nachricht')");
  await until(page, "document.querySelector('nav [aria-haspopup=menu], [aria-haspopup=menu]')");
  await ask(page, "[...document.querySelectorAll('[aria-haspopup=menu]')].find((b) => b.previousElementSibling?.innerText.includes('Neue Nachricht')).click()");
  await until(page, "document.querySelector('[role=menu]')");
  await ask(page, `[...document.querySelectorAll("[role=menuitem]")].find((i) => i.innerText.trim() === "Aus einer Vorlage …").click()`);
  await choose(page, "Danke");
  await until(page, `${field}?.value.startsWith("Danke!\\nBis bald") && ${subject}.value === "Vielen Dank"`);
}, { templates: two() });

inBrowser("a message becomes a template, and is managed in the settings", "/mailbox/100/m/1001", { ...phone, ...never }, async (page, api) => {
  await answer(page);
  await pick(page, "Als Vorlage speichern");
  await until(page, `${dialog}?.querySelector("input")`);
  await ask(page, `${dialog}.querySelector("input").select()`);
  await page.type("Oma");
  await page.press("Enter");
  await until(page, `${notice}?.includes("Vorlage „Oma“ gespeichert")`);
  assert.equal(JSON.parse(api.asked.find((a) => a.startsWith("POST /templates")).slice(16)).fromMessage, true);
});

inBrowser("the settings create, change and delete them", "/settings/mail", wide, async (page, api) => {
  await click(page, "Neue Vorlage");
  await until(page, editor);
  await until(page, "document.activeElement.tagName === 'INPUT'");
  await page.type("Rechnung");
  await ask(page, `${editor}.focus()`);
  await page.type("Your bill");
  assert.equal(await ask(page, "!!document.querySelector('[data-image-picker]')"), false); // no images here
  await click(page, "Speichern");
  await until(page, `!${editor} && button("Rechnung ändern")`);
  assert.equal(api.templates.at(-1).rich[0].spans[0].text, "Your bill");
  await click(page, "Danke ändern");
  await until(page, "document.querySelector('textarea')?.value.startsWith('Danke!')");
  await ask(page, "[...document.querySelectorAll('form label')].find((l) => l.innerText.includes('Mit Formatierung')).click()");
  await until(page, `${editor}?.innerText.includes("Bis bald")`);
  await click(page, "Speichern");
  await until(page, `!${editor}`);
  assert.equal(api.templates[0].rich.length, 2);
  await click(page, "Danke löschen");
  await until(page, `${dialog}?.innerText.includes("Die Vorlage „Danke“ löschen?")`);
  await ask(page, `[...${dialog}.querySelectorAll("button")].find((b) => b.innerText === "Löschen").click()`);
  await until(page, "!button('Danke ändern')");
  assert.deepEqual(api.templates.map((x) => x.name), ["Einladung", "Rechnung"]);
}, { templates: two(), formatting: true });

inBrowser("a template that is not saved is not lost without asking", "/settings/mail", wide, async (page, api) => {
  const asks = `${dialog}?.innerText.includes("Die Vorlage ist noch nicht gespeichert.")`;
  await click(page, "Danke ändern");
  await until(page, "document.querySelector('textarea')?.value.startsWith('Danke!')");
  // Nothing was written, so nothing is asked.
  await click(page, "Einladung ändern");
  await until(page, "document.querySelector('textarea') === null || !document.querySelector('textarea').value.startsWith('Danke!')");
  await click(page, "Neue Vorlage");
  await until(page, "document.activeElement.tagName === 'INPUT'");
  await page.type("Halb fertig");
  await click(page, "Danke ändern");
  await until(page, asks);
  await page.press("Escape");
  await until(page, `!${dialog}`);
  assert.equal(await ask(page, "[...document.querySelectorAll('input')].some((i) => i.value === 'Halb fertig')"), true);
  await click(page, "Kalender");
  await until(page, asks);
  await ask(page, `[...${dialog}.querySelectorAll("button")].find((b) => b.innerText === "Verwerfen").click()`);
  await until(page, "location.pathname.startsWith('/calendar')");
  assert.equal(api.templates.length, 2);
}, { templates: two() });
});
