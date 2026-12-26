// Ending newsletters, in a real browser with a made-up API. See browser.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, inBrowser, phone, until, wide } from "../browser.mjs";
import { field, notice } from "../writing.mjs";

const dialog = "document.querySelector('dialog[open]')";
const said = (text) => `${dialog}?.innerText.includes(${JSON.stringify(text)})`;
const inDialog = (page, name) => ask(page, `[...${dialog}.querySelectorAll("button, a")].find((b) => b.innerText.trim() === ${JSON.stringify(name)}).click()`);
const asked = (api) => api.asked.filter((a) => a.includes("/unsubscribe")).map((a) => JSON.parse(a.slice(a.indexOf("{"))).way);
const all = { oneClick: true, host: "news.example.org", page: "https://news.example.org/u?id=1", mail: "off@example.org" };

describe("ending newsletters", { concurrency: 4 }, () => {
inBrowser("one click asks first, and says afterwards when that was", "/mailbox/100/m/1002", wide, async (page, api) => {
  await click(page, "Abbestellen");
  await until(page, said("Scrinium teilt news.example.org mit"));
  await page.press("Escape");
  await until(page, `!${dialog}`);
  assert.deepEqual(asked(api), []);
  await click(page, "Abbestellen");
  await until(page, said("Scrinium teilt"));
  await inDialog(page, "Abbestellen");
  await until(page, `${notice}?.includes("news.example.org weiß") && button("Noch einmal abbestellen") && document.querySelector("main").innerText.includes("Abbestellt am")`);
  assert.deepEqual(asked(api), ["oneClick"]);
}, { newsletters: { 1002: { ...all } } });

inBrowser("if one click fails, the next way follows, and the mail is a draft", "/mailbox/100/m/1002", wide, async (page, api) => {
  await click(page, "Abbestellen");
  await until(page, said("Scrinium teilt"));
  await inDialog(page, "Abbestellen");
  await until(page, `${dialog}?.querySelector("[role=alert]")?.innerText.includes("abgelehnt (Fehler 404)") && ${said("Eine Nachricht an off@example.org")}`);
  await inDialog(page, "Nachricht schreiben");
  await until(page, `${field} && !${dialog}`);
  assert.deepEqual(asked(api), ["oneClick", "mail"]);
  assert.equal(api.drafts.at(-1).to, "off@example.org");
}, { newsletters: { 1002: { ...all } }, listRefuses: true });

inBrowser("a page opens in a tab of its own, and shows both names of its host", "/mailbox/100/m/1002", wide, async (page, api) => {
  await click(page, "Abbestellen");
  await until(page, said("bücher.example (xn--bcher-kva.example)"));
  await until(page, said("nicht verschlüsselt"));
  await until(page, said("welcher Mailserver deine Absender prüft"));
  const link = await ask(page, `(() => { const a = ${dialog}.querySelector("a"); a.addEventListener("click", (e) => e.preventDefault()); return [a.href, a.target, a.rel]; })()`);
  assert.deepEqual(link, ["http://xn--bcher-kva.example/u", "_blank", "noopener noreferrer"]);
  await inDialog(page, "Seite öffnen");
  await until(page, `!${dialog} && document.querySelector("main").innerText.includes("Die Seite zum Abbestellen hast du am")`);
  assert.deepEqual(asked(api), ["page"]);
}, { newsletters: { 1002: { host: "bücher.example", ascii: "xn--bcher-kva.example", page: "http://xn--bcher-kva.example/u", obstacle: "notReal" } }, senderCheck: "noServer" });

inBrowser("only newsletters have the button, also on phones", "/mailbox/100/m/1001", phone, async (page) => {
  await until(page, "document.querySelector('main').innerText.includes('Hi everyone')");
  assert.equal(await ask(page, "!!button('Abbestellen')"), false);
  await ask(page, "history.pushState(null, '', '/mailbox/100/m/1002'), dispatchEvent(new PopStateEvent('popstate')), 1");
  await click(page, "Abbestellen");
  await until(page, said("keine bestätigte") + " || " + said("bestätigte Unterschrift"));
  await inDialog(page, "Anderer Weg");
  await until(page, said("In einem neuen Tab"));
}, { newsletters: { 1002: { ...all, oneClick: false, obstacle: "notSigned" } } });
});
