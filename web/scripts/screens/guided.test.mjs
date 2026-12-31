// The form for a new account: it knows the provider from the address, and says what to do there. See
// browser.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, happens, inBrowser, phone, tooSmall, until, wide } from "../browser.mjs";
import { at, dialog, field, pick, sent, type } from "../settings.mjs";

const [email, provider, password] = ["E-Mail-Adresse", "Anbieter", "Passwort"];
const chosen = `${field(provider)}.selectedOptions[0].text`;
const steps = "document.querySelector('[data-steps]')";
const said = (text) => `document.querySelector("main").innerText.includes(${JSON.stringify(text)})`;
const legends = "[...document.querySelectorAll('main legend')].filter((l) => /IMAP|SMTP/.test(l.innerText) && l.checkVisibility()).map((l) => l.innerText)";
const host = (i) => `[...document.querySelectorAll("main fieldset input:not([type])")][${i}].value`;
const submit = (page) => ask(page, "document.querySelector('main form').requestSubmit()");
/** Leaves the field for the address, as a click elsewhere does. */
const leave = (page) => ask(page, "document.activeElement.blur()");
const lookedUp = (api) => sent(api, "POST /accounts/mail-server").map((b) => b.of);
const made = "/settings/accounts/new";

describe("a new account, step by step", { concurrency: 4 }, () => {
inBrowser("Gmail: known by the address, with steps and an app password", made, wide, async (page, api) => {
  await type(page, email, "ann@gmail.com");
  await until(page, `${chosen} === "Gmail" && ${steps}?.innerText.includes("Bestätigung in zwei Schritten")`);
  const links = await ask(page, `[...${steps}.querySelectorAll("a")].map((a) => [a.host, a.target, a.rel])`);
  assert.deepEqual(links, [["myaccount.google.com", "_blank", "noreferrer"], ["myaccount.google.com", "_blank", "noreferrer"]]);
  // What Scrinium knows does not have to be read.
  assert.deepEqual(await ask(page, legends), []);
  // The normal password is noticed before it goes anywhere, and the focus stays.
  await type(page, "App-Passwort", "Secret123");
  assert.equal(await ask(page, said("sieht nicht nach einem App-Passwort aus")), false);
  await leave(page);
  await until(page, said("sieht nicht nach einem App-Passwort aus"));
  await type(page, "App-Passwort", "abcd efgh ijkl mnop");
  await until(page, `!${said("sieht nicht nach einem App-Passwort aus")} && document.activeElement === ${field("App-Passwort")}`);
  await submit(page);
  await until(page, `${at("/settings/accounts")} && button("ann@gmail.com bearbeiten") && !${dialog}`);
  const [tested, created] = [sent(api, "POST /accounts/test")[0], sent(api, "POST /accounts")[0]];
  assert.deepEqual([tested.password, created.password, created.mail.imapHost, created.mail.username], ["abcdefghijklmnop", "abcdefghijklmnop", "imap.gmail.com", "ann@gmail.com"]);
  assert.deepEqual(lookedUp(api), []); // nobody has to be asked
});

inBrowser("the provider follows the address, until the user has chosen one", made, wide, async (page) => {
  await type(page, email, "ann@gmx.de");
  await until(page, `${chosen} === "GMX"`);
  await type(page, email, "ann@web.de");
  await until(page, `${chosen} === "Web.de" && ${steps}.innerText.includes("Web.de")`);
  await type(page, email, "ann@posteo.de");
  await until(page, `${chosen} === "Posteo" && !${steps}`); // it wants nothing first
  await pick(page, provider, "0");
  await until(page, `${chosen} === "Anderer" && ${legends}.length === 2`);
  await type(page, email, "ann@gmail.com");
  assert.equal(await ask(page, chosen), "Anderer");
  await type(page, email, "ann@outlook.com"); // where no password works
  await until(page, said("nimmt hier keine Passwörter an"));
});

inBrowser("a refused login keeps the form open", made, wide, async (page, api) => {
  await type(page, email, "ann@gmx.de");
  await type(page, password, "wrong");
  await submit(page);
  await until(page, `${said("Hast du oben alle Schritte für GMX gemacht?")} && button("Trotzdem speichern")`);
  assert.deepEqual(sent(api, "POST /accounts"), []);
  assert.equal(await ask(page, "!!button('Verbindung testen')"), false);
  // Another try, and then without one.
  await type(page, password, "geheim");
  await type(page, password, "wrong");
  await until(page, "!button('Trotzdem speichern') && button('Verbindung testen')");
  await submit(page);
  await click(page, "Trotzdem speichern");
  await until(page, `${at("/settings/accounts")} && button("ann@gmx.de bearbeiten") && !${dialog}`);
  assert.equal(sent(api, "POST /accounts/test").length, 2);
  assert.equal(sent(api, "POST /accounts").length, 1);
});

inBrowser("the domain of a company at Google", made, wide, async (page, api) => {
  await type(page, email, "ann@company.example");
  await until(page, `${chosen} === "Anderer"`);
  await leave(page);
  await until(page, `${chosen} === "Gmail" && ${steps}.innerText.includes("Administrator")`);
  // The same domain stays known, another one does not.
  await type(page, email, "bob@company.example");
  assert.equal(await ask(page, chosen), "Gmail");
  await type(page, email, "bob@elsewhere.example");
  await until(page, `${chosen} === "Anderer" && ${host(0)} === ""`);
  assert.deepEqual(lookedUp(api), ["company.example"]);
});

inBrowser("servers that a domain names itself are shown, and go with it", made, wide, async (page, api) => {
  await type(page, email, "ann@own.example");
  await leave(page);
  await until(page, `${said("own.example nennt diese Server selbst")} && ${host(0)} === "mail.own.example" && ${host(1)} === "mail.own.example"`);
  await type(page, email, "ann@nothing.example");
  await until(page, `${host(0)} === "" && !${said("nennt diese Server selbst")}`);
  await type(page, email, "ann@own.example");
  await leave(page);
  await until(page, `${host(0)} === "mail.own.example"`);
  await type(page, password, "geheim");
  await submit(page);
  await until(page, at("/settings/accounts"));
  const [{ mail }] = sent(api, "POST /accounts");
  assert.deepEqual([mail.imapPort, mail.imapSecurity, mail.smtpPort, mail.smtpSecurity], [993, "tls", 587, "starttls"]);
});

inBrowser("servers that the user has entered stay", made, wide, async (page, api) => {
  await until(page, field(provider));
  await ask(page, "document.querySelector('main fieldset input:not([type])').focus()");
  await page.type("imap.example.org");
  await type(page, email, "ann@own.example");
  await leave(page);
  await type(page, email, "ann@gmail.com");
  assert.deepEqual([await ask(page, chosen), await ask(page, host(0))], ["Anderer", "imap.example.org"]);
  assert.deepEqual(lookedUp(api), []);
});

inBrowser("Outlook.com, for an administrator whose Scrinium is not set up", made, wide, async (page) => {
  await type(page, email, "ann@outlook.com");
  await until(page, `${chosen}.startsWith("Outlook.com") && ${said("einmal eingerichtet werden")}`);
  assert.match(await ask(page, "[...document.querySelectorAll('main a')].find((a) => a.innerText === 'So richtest du es ein').href"), /docs\/oauth\.md#microsoft$/);
  // A password would be of no use, so there is no field for one.
  assert.deepEqual(await ask(page, `[!!${field(password)}, button("Speichern").disabled, !!button("Verbindung testen")]`), [false, true, false]);
});
inBrowser("Outlook.com, for someone else", made, wide, async (page) => {
  await type(page, email, "ann@firm.example");
  await leave(page);
  await until(page, said("Frag, wer es betreibt."));
  assert.equal(await ask(page, "[...document.querySelectorAll('main a')].some((a) => a.innerText === 'So richtest du es ein')"), false);
}, { admins: ["tom"] });
inBrowser("Outlook.com, once it is set up", made, phone, async (page) => {
  await type(page, email, "ann@outlook.com");
  await until(page, `${steps}?.innerText.includes("IMAP") && button("Mit Microsoft anmelden")`);
  assert.equal(await ask(page, `${steps}.querySelectorAll("li").length`), 2);
}, { microsoft: { ends: "well" } });

inBrowser("of Google and Microsoft, only the mail can be used", made, wide, async (page) => {
  await type(page, email, "ann@gmail.com");
  await until(page, `${chosen} === "Gmail"`);
  await pick(page, "Was das Konto hat", "both");
  await until(page, `${chosen} === "Anderer" && ${said("Bei Gmail kann Scrinium nur die Mail nutzen")}`);
  await pick(page, "Was das Konto hat", "mail");
  await until(page, `${chosen} === "Gmail" && !${said("nur die Mail nutzen")}`);
});

inBrowser("what is missing in the closed servers opens them", made, wide, async (page) => {
  await type(page, email, "ann@posteo.de");
  await type(page, password, "geheim");
  await ask(page, "document.querySelector('main details summary').click()");
  await until(page, `${legends}.length === 2`);
  await ask(page, `(() => { const f = ${field("Benutzername")}; f.focus(); f.select(); })()`);
  await page.press("Backspace");
  await ask(page, "document.querySelector('main details summary').click()");
  await until(page, `${legends}.length === 0`);
  await submit(page);
  await until(page, `${legends}.length === 2 && document.activeElement === ${field("Benutzername")}`);
});

inBrowser("on a phone, in English, and with the keyboard", made, phone, async (page) => {
  await until(page, field("Email address"));
  await ask(page, `${field("Email address")}.focus()`);
  await page.type("ann@icloud.com");
  await until(page, `${steps}?.innerText.includes("Apple")`);
  assert.equal(await ask(page, "document.documentElement.scrollWidth - innerWidth"), 0);
  assert.deepEqual(await ask(page, tooSmall(48)), []);
  await page.press("Tab"); // the provider
  await page.press("Tab");
  assert.equal(await ask(page, "document.activeElement.innerText"), "How to do it");
  await page.press("Tab");
  assert.equal(await ask(page, `document.activeElement === ${field("App password")}`), true);
}, { language: "en" });

inBrowser("the form for an account that is there stays as it was", "/settings/accounts/1", wide, async (page, api) => {
  await until(page, `${field(email)}?.value`);
  assert.equal(await ask(page, `!!${field(provider)} || !!${steps}`), false);
  await until(page, `${legends}.length >= 2`);
  await type(page, "Name des Kontos", "Zuhause");
  await submit(page);
  await until(page, `${at("/settings/accounts")} && button("Zuhause bearbeiten")`);
  await happens(() => sent(api, "PATCH /accounts/1").length === 1);
  assert.deepEqual(sent(api, "POST /accounts/test"), []);
});
});
