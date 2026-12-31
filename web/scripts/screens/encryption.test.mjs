// Encrypted mail in a real browser, with a made-up API: reading, writing, and the settings with the keys. See browser.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, happens, inBrowser, phone, tooSmall, until, wide } from "../browser.mjs";
import { at, dialog, field, open, sent, stay, type } from "../settings.mjs";

const passphrase = "correct horse battery";
const says = (what) => `document.querySelector("main").innerText.includes(${JSON.stringify(what)})`;
const line = "document.querySelector('[data-protection]')";
const state = (which) => `${line}?.dataset.protection === ${JSON.stringify(which)}`;
const locked = { state: "locked", signature: "valid", verified: false };
/** Enters the passphrase in the window that asks for it. */
async function unlock(page, text = passphrase) {
  await until(page, `${dialog}?.querySelector("input[name=passphrase]")`);
  await ask(page, `${dialog}.querySelector("input[name=passphrase]").focus()`);
  await page.type(text);
  await page.press("Enter");
}
const box = (name) => `[...document.querySelectorAll("[data-protect] label")].find((l) => l.innerText.trim() === ${JSON.stringify(name)}).querySelector("input")`;
const fits = "document.querySelector('main').scrollWidth <= innerWidth && [...document.querySelectorAll('main *')].filter((e) => e.getClientRects().length).every((e) => e.getBoundingClientRect().right <= innerWidth + 1)";

describe("encrypted mail", { concurrency: 4 }, () => {
for (const [where, size] of [["on a computer", wide], ["on a phone", phone]]) {
  inBrowser(`reading needs the passphrase, ${where}`, "/m/1001", size, async (page, api) => {
    await until(page, state("locked"));
    assert.equal(await ask(page, `${says("Kein Text")} || !!document.querySelector("main ul[aria-label=Anhänge]")`), false);
    assert.equal(await ask(page, `${line}.querySelector("button").offsetHeight >= 44`), true);
    await click(page, "Entsperren");
    await unlock(page, "wrong");
    await until(page, `${dialog}?.innerText.includes("Die Passphrase passt nicht") && ${dialog}.querySelector("input").value === ""`);
    await unlock(page);
    await until(page, `!${dialog} && ${state("valid")} && document.querySelector("main ul[aria-label=Anhänge]")`);
    assert.equal(await ask(page, `${line}.innerText.startsWith("Verschlüsselt. Gültige Unterschrift.")`), true);
    assert.deepEqual(sent(api, "POST /keys/unlock").at(-1), { passphrase });
  }, { keys: "locked", protections: { 1001: locked } });
}

for (const [name, protection, text] of [
  ["another key", { state: "noKey" }, "den du hier nicht hast"],
  ["a changed message", { state: "broken" }, "unterwegs verändert"],
  ["S/MIME", { state: "smime" }, "S/MIME"],
  ["a wrong signature", { state: "", signature: "wrong" }, "Die Unterschrift stimmt nicht"],
  ["a signature of someone else", { state: "open", signature: "otherSender" }, "jemand anderes als der Absender"],
  ["an unknown signature", { state: "", signature: "unknown" }, "den du nicht kennst"],
  ["no signature", { state: "open", signature: "" }, "Verschlüsselt. Nicht unterschrieben"],
  ["a key that was compared", { state: "", signature: "valid", verified: true }, "du hast den Schlüssel verglichen"],
]) {
  inBrowser(`what a message says: ${name}`, "/m/1001", wide, async (page) => {
    await until(page, `${line}?.innerText.includes(${JSON.stringify(text)})`);
    const loud = protection.signature === "wrong" || protection.signature === "otherSender";
    assert.equal(await ask(page, `${line}.getAttribute("role") === "alert"`), loud);
  }, { keys: "unlocked", protections: { 1001: { signature: "", verified: false, ...protection } } });
}

inBrowser("an ordinary message says nothing about it", "/m/1001", wide, async (page) => {
  await until(page, "document.querySelector('main ul[aria-label=Anhänge]')");
  assert.equal(await ask(page, `!!${line} || !!document.querySelector("[data-offer]")`), false);
}, { keys: "unlocked" });

inBrowser("the key of a sender, and another one for the same person", "/m/1001", wide, async (page, api) => {
  await until(page, "document.querySelector('[data-offer]')?.innerText.includes('einen anderen Schlüssel')");
  await click(page, "Schlüssel übernehmen");
  await until(page, `${dialog}?.innerText.includes("Es gibt schon einen anderen") || ${dialog}?.innerText.includes("schon einen anderen Schlüssel")`);
  await stay(page);
  assert.equal(sent(api, "POST /keys/others").length, 1);
  await click(page, "Schlüssel übernehmen");
  await until(page, dialog);
  await ask(page, `[...${dialog}.querySelectorAll("button")].find((b) => b.innerText === "Ersetzen").click()`);
  await until(page, "!document.querySelector('[data-offer]') && document.body.innerText.includes('jetzt verschlüsselt schreiben')");
  assert.deepEqual(sent(api, "POST /keys/others").map((b) => b.replace), [false, false, true]);
}, { keys: "unlocked", offers: { 1001: { part: "2", fingerprint: "ABCD".repeat(10), another: true } } });

inBrowser("an answer to an encrypted message is encrypted, and quotes nothing before the passphrase", "/m/1001", wide, async (page, api) => {
  await until(page, state("locked"));
  await page.press("r");
  await unlock(page);
  await until(page, "document.querySelector('[data-protect]')");
  assert.deepEqual(await ask(page, `[${box("Verschlüsseln")}.checked, ${box("Unterschreiben")}.checked]`), [true, true]);
  // The answer would show what was encrypted.
  await ask(page, `${box("Verschlüsseln")}.click()`);
  await until(page, "document.querySelector('[data-protect]').innerText.includes('eine Nachricht, die verschlüsselt war')");
  await ask(page, `${box("Verschlüsseln")}.click()`);
  await until(page, "!document.querySelector('[data-protect]').innerText.includes('eine Nachricht, die verschlüsselt war')");
  assert.equal(sent(api, "POST /drafts").length, 2);
}, { keys: "locked", protections: { 1001: locked } });

inBrowser("writing: what is missing for encrypting, and the passphrase for signing", "/", wide, async (page, api) => {
  await until(page, "button('Neue Nachricht')");
  await click(page, "Neue Nachricht");
  await until(page, "document.querySelector('[data-protect]')");
  assert.equal(await ask(page, `${box("Verschlüsseln")}.checked`), false);
  await page.type("carl@example.org, nobody@example.org, anna@example.org");
  await ask(page, `${box("Verschlüsseln")}.click()`);
  const missing = `[...document.querySelectorAll("[data-protect] [role=status] p")].map((p) => p.innerText)`;
  await until(page, `${missing}.length === 2 && ${box("Unterschreiben")}.checked`);
  assert.deepEqual(await ask(page, `${missing}.map((t) => t.split(" ")[1])`), ["carl@example.org", "nobody@example.org"]);
  await ask(page, `[...document.querySelectorAll("[data-protect] button")][1].click()`);
  await until(page, `${missing}[1]?.includes("veröffentlicht keinen Schlüssel")`);
  await ask(page, `[...document.querySelectorAll("[data-protect] button")][0].click()`);
  await until(page, `${missing}.length === 1`);

  // Someone else has locked it meanwhile. The text is still there when the passphrase is asked for, and it is sent then.
  await click(page, "Senden");
  await until(page, `${dialog}?.querySelector("input[name=passphrase]")`);
  assert.equal(await ask(page, "!!document.querySelector('form[aria-label] [role=alert]')"), false);
  await unlock(page);
  await until(page, "!document.querySelector('[data-protect]')");
  assert.equal(sent(api, "POST /messages/send").length, 2);
  const stored = sent(api, "PUT /drafts/").length === 0 ? api.asked.filter((a) => a.startsWith("PUT /drafts/")).at(-1) : "";
  assert.ok(stored.includes('"encrypt":true') && stored.includes('"sign":true'), stored);
}, { keys: "locked", otherKeys: ["anna@example.org"] });

inBrowser("whoever has no key sees nothing of it when writing", "/", wide, async (page) => {
  await until(page, "button('Neue Nachricht')");
  await click(page, "Neue Nachricht");
  await until(page, "document.querySelector('[data-compose] form')");
  await happens(() => true);
  assert.equal(await ask(page, "!!document.querySelector('[data-protect]')"), false);
}, {});

inBrowser("making a key, a backup, and deleting it", "/settings/encryption", wide, async (page, api) => {
  await until(page, `${open("encryption")} && button("Schlüssel erzeugen")`);
  await click(page, "Schlüssel erzeugen");
  await until(page, `document.querySelector("fieldset input:checked")`);
  await type(page, "Passphrase", passphrase);
  await type(page, "Passphrase noch einmal", "correct horse");
  await until(page, says("nicht gleich"));
  assert.equal(await ask(page, "[...document.querySelectorAll('main form button')].find((b) => b.type === 'submit').disabled"), true);
  // Browsers must not take it for the password of Scrinium.
  assert.equal(await ask(page, "[...document.querySelectorAll('main input[type=password]')].every((i) => i.autocomplete === 'off')"), true);
  await type(page, "Passphrase noch einmal", passphrase);
  await page.press("Enter");
  await until(page, `${says("Dein Schlüssel ist fertig")} && document.querySelector("[data-key]")`);
  assert.deepEqual(sent(api, "POST /keys"), [{ addresses: ["robin@example.org"], passphrase }]);

  await page.run("HTMLAnchorElement.prototype.click = function () { window.saved = { name: this.download, text: decodeURIComponent(this.href.split(',')[1]) }; }");
  await click(page, "Sicherung herunterladen");
  await until(page, `${dialog}?.querySelector("input[type=password]")`); // who is there?
  await ask(page, `${dialog}.querySelector("input[type=password]").focus()`);
  await page.type("geheim");
  await page.press("Enter");
  await until(page, "window.saved");
  assert.deepEqual(await page.run("[window.saved.name.startsWith('scrinium-private-0x'), window.saved.text]"), [true, "-----BEGIN PGP PRIVATE KEY BLOCK-----"]);

  await click(page, "Sperren");
  await until(page, `button("Entsperren") && !button("Sperren") && ${says("gesperrt")}`);
  await ask(page, "document.querySelector('[data-key] button:last-child').click()");
  await until(page, says("nie wieder lesen"));
  await ask(page, "document.querySelector('[data-key] [role=alert] button').click()");
  await until(page, "!document.querySelector('[data-key]')");
}, { confirmFirst: true });

inBrowser("bringing a key from another program", "/settings/encryption", wide, async (page) => {
  await click(page, "Schlüssel mitbringen");
  await until(page, "document.querySelector('main textarea')");
  await ask(page, "document.querySelector('main textarea').focus()");
  await page.type("hello");
  await type(page, "Passphrase", "x");
  await page.press("Enter");
  await until(page, says("Darin ist kein solcher Schlüssel"));
  await ask(page, "(() => { const f = document.querySelector('main textarea'); f.focus(); f.select(); })()");
  await page.type("-----BEGIN PGP PRIVATE KEY BLOCK-----");
  await type(page, "Passphrase", passphrase);
  await page.press("Enter");
  await until(page, "document.querySelector('[data-key]')?.innerText.includes('old@example.org')");
}, {});

inBrowser("the keys of others: searching, adding, comparing and deleting", "/settings/encryption", phone, async (page, api) => {
  await until(page, "document.querySelector('[data-other=\"anna@example.org\"]')");
  assert.equal(await ask(page, fits), true);
  assert.deepEqual(await ask(page, tooSmall(44)), []);
  const address = "document.querySelector('main input[type=email]')";
  await ask(page, `${address}.focus()`);
  await page.type("nobody@example.org");
  await page.press("Enter");
  await until(page, says("veröffentlicht keinen Schlüssel"));
  await ask(page, `${address}.select()`);
  await page.type("carl@example.org");
  await page.press("Enter");
  await until(page, `document.querySelector('[data-other="carl@example.org"]')?.innerText.includes("von der Domain") && ${address}.value === ""`);

  for (const replaced of [false, true]) {
    await click(page, "Schlüssel hinzufügen");
    await until(page, "document.querySelector('main textarea')");
    await ask(page, "document.querySelector('main textarea').focus()");
    await page.type("-----BEGIN PGP PUBLIC KEY BLOCK-----");
    await ask(page, "[...document.querySelectorAll('main form button')].findLast((b) => b.type === 'submit').click()");
    if (replaced) {
      await until(page, `${dialog}?.innerText.includes("Er endet auf 11111111, der neue auf 22222222")`);
      await ask(page, `[...${dialog}.querySelectorAll("button")].find((b) => b.innerText === "Ersetzen").click()`);
    }
    await until(page, "document.querySelector('[data-other=\"file@example.org\"]') && !document.querySelector('main textarea')");
  }
  await ask(page, "document.querySelector('[data-other=\"carl@example.org\"] input[type=checkbox]').click()");
  await until(page, "document.querySelector('[data-other=\"carl@example.org\"] input[type=checkbox]').checked");
  await happens(() => api.asked.some((a) => a.startsWith("PATCH /keys/others/") && a.includes('"verified":true')));
  await click(page, "Schlüssel von carl@example.org löschen");
  await until(page, "document.querySelector('[data-other=\"carl@example.org\"] [role=alert] button')");
  await ask(page, "document.querySelector('[data-other=\"carl@example.org\"] [role=alert] button').click()");
  await until(page, "!document.querySelector('[data-other=\"carl@example.org\"]')");
}, { keys: "unlocked", otherKeys: ["anna@example.org"] });

inBrowser("without a secret key, the settings say why there is none", "/settings/encryption", wide, async (page) => {
  await until(page, says("Scrinium hat keinen geheimen Schlüssel"));
  assert.equal(await ask(page, "!!button('Schlüssel erzeugen')"), false);
  assert.equal(await ask(page, at("/settings/encryption")), true);
}, { secretKey: false });
});
