// Creating the first user in a real browser, with a made-up API. See browser.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, inBrowser, phone, tooSmall, until, wide } from "../browser.mjs";
import { at, field, onlyOnThePage, sent, type } from "../settings.mjs";

const setupCode = "7KQF-M2XR-9TBD";
const code = field("Einrichtungscode");
const form = `heading() === "Scrinium einrichten" && ${code}`;
const says = (what) => `document.querySelector("[role=alert], [role=status]")?.innerText.includes(${JSON.stringify(what)})`;
async function fill(page, name = "robin", password = "a long password") {
  await type(page, "Benutzername", name);
  await type(page, "Passwort", password);
  await type(page, "Passwort noch einmal", password);
}

describe("the first user", { concurrency: 4 }, () => {
inBrowser("is created with the code from the log, and is in Scrinium", "/", wide, async (page, api) => {
  await until(page, `${form} && document.activeElement === ${code}`);
  await type(page, "Einrichtungscode", "2222-2222-2222");
  await fill(page);
  await page.press("Enter");
  await until(page, says("Das ist nicht der Einrichtungscode."));
  // Everything else stays, so that only the code has to be typed again.
  await type(page, "Einrichtungscode", "7kqf m2xr 9tbd");
  await page.press("Enter");
  await until(page, `heading() === "Willkommen, robin"`);
  await click(page, "Jetzt nicht");
  await until(page, `${at("/")} && button("Neue Nachricht")`);
  assert.deepEqual(sent(api, "POST /setup").map((b) => [b.code, b.name]), [["2222-2222-2222", "robin"], ["7kqf m2xr 9tbd", "robin"]]);
}, { setupCode });

inBrowser("the link in the log has the code", "/", wide, async (page, api) => {
  await until(page, form);
  await page.goto(`${await page.run("location.origin")}/setup#${setupCode}`);
  await until(page, `${form} && ${code}.value === "${setupCode}" && document.activeElement === ${field("Benutzername")}`);
  await fill(page);
  await page.press("Enter");
  await until(page, `heading() === "Willkommen, robin" && location.pathname === "/invite" && location.hash === ""`);
  await onlyOnThePage(page, api, setupCode);
}, { setupCode });

inBrowser("if someone else was faster, there is the login, which says why", "/calendar/week/2026-12-24", wide, async (page) => {
  await until(page, form);
  await page.run(`fetch("/api/v1/setup", { method: "POST", body: JSON.stringify({ code: "${setupCode}", name: "anna", password: "a long password" }) })`);
  await type(page, "Einrichtungscode", setupCode);
  await fill(page);
  await page.press("Enter");
  await until(page, `button("Anmelden") && !${code} && ${says("Es gibt schon einen Benutzer")}`);
}, { setupCode });

inBrowser("a password that is too short, and too many attempts", "/", phone, async (page, api) => {
  await until(page, form);
  assert.deepEqual(await ask(page, tooSmall(44)), []);
  assert.equal(await ask(page, "document.documentElement.scrollWidth <= innerWidth"), true);
  await type(page, "Einrichtungscode", setupCode);
  await fill(page, "robin", "short");
  await page.press("Enter");
  await until(page, `${field("Passwort")}.validity.tooShort`);
  await fill(page);
  await page.press("Enter");
  await until(page, says("Zu viele Fehlversuche. "));
  assert.equal(sent(api, "POST /setup").length, 1);
}, { setupCode, tooManyAttempts: true });

inBrowser("with a user, nobody sees any of it", "/setup", wide, async (page) => {
  await until(page, `button("Anmelden")`);
  assert.equal(await ask(page, `!!${code}`), false);
}, { loggedOut: true });
});
