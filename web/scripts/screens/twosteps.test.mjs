// The login in two steps in a real browser, with a made-up API: the code after the password, and the settings
// for it. See browser.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, happens, inBrowser, phone, tooSmall, until, wide } from "../browser.mjs";
import { at, dialog, discard, field, sent, stay, type } from "../settings.mjs";

const out = { loggedOut: true, twoSteps: true };
const alert = "document.querySelector('main [role=alert]')";
const says = (what) => `document.body.innerText.includes(${JSON.stringify(what)})`;
const title = (what) => `heading() === ${JSON.stringify(what)}`;
const inside = `${at("/")} && !!button("Neue Nachricht")`;
const step = `${title("Noch ein Schritt")} && document.activeElement === ${field("Code aus der App")}`;
async function logIn(page) {
  await type(page, "Benutzername", "robin");
  await type(page, "Passwort", "a long password");
  await page.press("Enter");
}
/** The recovery codes that are shown. */
const shown = `[...document.querySelectorAll("[data-recovery] li")].map((l) => l.innerText)`;
const confirm = async (page, code) => {
  await until(page, `${dialog}?.querySelector("input[name=code]")`);
  await ask(page, `${dialog}.querySelector("input[type=password]").focus()`);
  await page.type("geheim");
  await ask(page, `${dialog}.querySelector("input[name=code]").focus()`);
  await page.type(code);
  await page.press("Enter");
};

describe("the login in two steps", { concurrency: 4 }, () => {
for (const [where, size] of [["on a computer", wide], ["on a phone", phone]]) {
  inBrowser(`a code after the password, ${where}`, "/", size, async (page, api) => {
    await logIn(page);
    await until(page, step);
    // Phones offer the code, and show digits.
    assert.deepEqual(await ask(page, `["autocomplete", "inputmode"].map((n) => ${field("Code aus der App")}.getAttribute(n))`), ["one-time-code", "numeric"]);
    assert.deepEqual(await ask(page, tooSmall(44)), []);
    await page.type("111111");
    await page.press("Enter");
    await until(page, `${alert}?.innerText.includes("falsch") && ${field("Code aus der App")}.value === "" && ${field("Code aus der App")}.getAttribute("aria-describedby") === ${alert}.id`);
    await type(page, "Code aus der App", "123 456");
    await page.press("Enter");
    await until(page, size === phone ? at("/") + ` && !${says("Noch ein Schritt")}` : inside);
    assert.deepEqual(sent(api, "POST /auth/login/code"), [{ ticket: "made-up-ticket", code: "111111" }, { ticket: "made-up-ticket", code: "123 456" }]);
  }, out);
}

inBrowser("without the app, a recovery code does it", "/", wide, async (page) => {
  await logIn(page);
  await until(page, step);
  await click(page, "Ohne die App");
  await until(page, `${title("Ohne die App")} && document.activeElement === ${field("Wiederherstellungscode")} && ${field("Wiederherstellungscode")}.inputMode === "text"`);
  await page.type("b222 3333 4444 5552");
  await page.press("Enter");
  await until(page, `${inside} && ${says("Du hast noch 9 Wiederherstellungscodes.")}`);
}, out);

inBrowser("a login that took too long begins again with the password", "/", wide, async (page) => {
  await logIn(page);
  await until(page, step);
  await page.type("999999");
  await page.press("Enter");
  await until(page, `${title("Anmelden")} && ${alert}?.innerText.includes("Melde dich noch einmal an") && ${field("Passwort")}.value === "" && ${field("Benutzername")}.value === "robin"`);
  await type(page, "Passwort", "a long password");
  await page.press("Enter");
  await until(page, step);
  await click(page, "Zurück");
  await until(page, `${title("Anmelden")} && !${alert} && ${field("Passwort")}.value === ""`);
}, out);

inBrowser("whoever uses an invitation needs the code, too", "/invite", wide, async (page, api) => {
  await page.run(`location.hash = ${JSON.stringify(api.invite("anna"))}`);
  await page.reload();
  await until(page, title("Hallo, anna"));
  await type(page, "Passwort", "a long password");
  await type(page, "Passwort noch einmal", "a long password");
  await page.press("Enter");
  await until(page, step);
  await page.type("111111");
  await page.press("Enter");
  await until(page, `${alert}?.innerText.includes("falsch")`);
  await type(page, "Code aus der App", "123456");
  await page.press("Enter");
  await until(page, `${inside} && location.hash === ""`);
}, { loggedOut: true, users: { anna: "twoSteps" } });

inBrowser("turning it on: the code of the app, and codes for when it is lost", "/settings/security", wide, async (page, api) => {
  await click(page, "Einschalten");
  await until(page, `document.querySelector("svg[role=img][aria-label='QR-Code für deine App'] path") && ${says("JBSW Y3DP EHPK 3PXP JBSW Y3DP EHPK 3PXP")}`);
  assert.equal(await ask(page, "document.querySelector('main a[href^=otpauth]').href"), "otpauth://totp/Scrinium:robin?secret=JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP&issuer=Scrinium");
  await type(page, "Code, den die App jetzt zeigt", "111111");
  await page.press("Enter");
  await until(page, `${says("Der Code ist falsch")} && ${field("Code, den die App jetzt zeigt")}.value === ""`);
  await type(page, "Code, den die App jetzt zeigt", "123456");
  await page.press("Enter");
  await until(page, `${shown}.length === 10`);
  assert.deepEqual(sent(api, "POST /auth/second-factor").at(-1), { setup: "made-up-setup", code: "123456" });
  const codes = await ask(page, shown);
  const file = await ask(page, "(({ href, download }) => ({ href, download }))(document.querySelector('[data-recovery] a'))");
  assert.equal(file.download, "scrinium-codes.txt");
  assert.equal(decodeURIComponent(file.href.split(",")[1]), `Wiederherstellungscodes für Scrinium, Benutzer robin\n\n${codes.join("\n")}\n`);
  // They are shown only once, so nobody leaves by accident.
  await click(page, "Konten");
  await until(page, `${dialog}?.innerText.includes("werden nur einmal gezeigt")`);
  await stay(page);
  await click(page, "Ich habe sie gesichert");
  await until(page, `${says("Eingeschaltet seit")} && ${says("noch 10 Wiederherstellungscodes")} && ${shown}.length === 0`);
}, {});

inBrowser("the settings for it fit on a phone", "/settings/security", phone, async (page) => {
  await click(page, "Einschalten");
  await until(page, `document.querySelector("svg[role=img] path") && ${field("Code, den die App jetzt zeigt")}`);
  const fits = "document.querySelector('main').scrollWidth <= innerWidth && [...document.querySelectorAll('main section *')].every((e) => e.getBoundingClientRect().right <= innerWidth)";
  assert.equal(await ask(page, fits), true);
  assert.deepEqual(await ask(page, tooSmall(44)), []);
  await type(page, "Code, den die App jetzt zeigt", "123456");
  await page.press("Enter");
  await until(page, `${shown}.length === 10`);
  assert.equal(await ask(page, fits), true);
  assert.deepEqual(await ask(page, tooSmall(44)), []);
  await click(page, "Zurück zu den Einstellungen");
  await until(page, `${dialog}?.innerText.includes("werden nur einmal gezeigt")`);
  await discard(page);
  await until(page, `!${dialog}`);
}, {});

inBrowser("new recovery codes, and turning it off, need the password and a code", "/settings/security", wide, async (page, api) => {
  await until(page, says("noch 10 Wiederherstellungscodes"));
  await click(page, "Neue Wiederherstellungscodes");
  const sure = `[...document.querySelectorAll("main [role=alert] button")][0]`;
  await until(page, sure);
  await ask(page, `${sure}.click()`);
  await confirm(page, "111111");
  await until(page, `${dialog}?.innerText.includes("Der Code ist falsch")`);
  // The password was right, so it stays.
  assert.deepEqual(await ask(page, `[...${dialog}.querySelectorAll("input")].map((i) => i.value)`), ["geheim", ""]);
  await ask(page, `${dialog}.querySelector("input[name=code]").focus()`);
  await page.type("123456");
  await page.press("Enter");
  await until(page, `!${dialog} && ${shown}.length === 10 && ${shown}[0].endsWith("5553")`);
  assert.deepEqual(sent(api, "POST /auth/confirm").at(-1), { password: "geheim", code: "123456" });
  await click(page, "Ich habe sie gesichert");
  await click(page, "Ausschalten");
  await until(page, sure);
  await ask(page, `${sure}.click()`);
  await until(page, `button("Einschalten") && !${says("Eingeschaltet seit")}`);
  await happens(() => api.asked.includes("DELETE /auth/second-factor"));
}, { twoSteps: true, confirmFirst: true });

inBrowser("without a secret key, the settings say why it cannot be turned on", "/settings/security", wide, async (page) => {
  await until(page, says("Scrinium hat keinen geheimen Schlüssel"));
  assert.equal(await ask(page, "!!button('Einschalten')"), false);
}, { secretKey: false });
});
