// Accounts with mail, with calendars and contacts, or with both, in a real browser with a
// made-up API. See browser.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, happens, inBrowser, phone, tooSmall, until, wide } from "../browser.mjs";
import { at, dialog, field, nav, open, pick, sent, type } from "../settings.mjs";

const [has, address, contacts, user, password] = ["Was das Konto hat", "Adresse", "Adresse für Kontakte", "Benutzername", "Passwort"];
const own = ["Benutzername für Kalender und Kontakte", "Passwort für Kalender und Kontakte"];
const box = (text) => `[...document.querySelectorAll("main li")].find((li) => li.innerText.includes(${JSON.stringify(text)}))`;
const labels = (text) => `[...${box(text)}.querySelectorAll("button")].map((b) => b.ariaLabel ?? b.innerText)`;
const said = (text) => `document.querySelector("main").innerText.includes(${JSON.stringify(text)})`;
const alert = "document.querySelector('main form [role=alert]')?.innerText";
const submit = (page) => ask(page, "document.querySelector('main form').requestSubmit()");
const listed = (name) => `${at("/settings/accounts")} && button(${JSON.stringify(`${name} bearbeiten`)}) && !${dialog}`;

describe("accounts", { concurrency: 4 }, () => {
inBrowser("the built-in server needs only a login", "/settings/accounts/new", wide, async (page, api) => {
  await until(page, field(has));
  await pick(page, has, "dav");
  await until(page, `${field(address)}?.value === "http://radicale:5232/" && ${field(address)}.disabled`);
  assert.equal(await ask(page, `!!${field("E-Mail-Adresse")} || !!${field("Anbieter")} || !!button("Suchen")`), false);
  await type(page, user, "robin");
  await type(page, password, "geheim");
  await submit(page);
  await until(page, listed("Scrinium"));
  const [created] = sent(api, "POST /accounts");
  assert.deepEqual([created.mail, created.dav, created.davPassword, created.password], [null, { builtin: true, address: "", mailLogin: false, username: "robin" }, "geheim", undefined]);
}, { builtinServer: "unused" });

inBrowser("another server is found by the address of the user", "/settings/accounts/new", wide, async (page, api) => {
  await until(page, field(has));
  await pick(page, has, "dav");
  await until(page, field("Server")); // once it is known which one is built in
  await pick(page, "Server", "other");
  await until(page, "button('Suchen')?.disabled"); // nothing to ask for
  await type(page, address, "robin@nowhere.example");
  await click(page, "Suchen");
  await until(page, said("keinen Server"));
  await type(page, address, "example.org");
  await click(page, "Suchen");
  await until(page, `${field(address)}.value === "https://calendars.example.org/" && ${field(contacts)}.value === "https://contacts.example.org/"`);
  assert.equal(await ask(page, said("keinen Server")), false);
  await type(page, user, "robin");
  await type(page, password, "geheim");
  await type(page, "Name des Kontos", "Verein");
  await click(page, "Verbindung testen");
  await until(page, "document.querySelector('main [role=status]')?.innerText.trim() === '✓ Anmeldung über CalDAV/CardDAV funktioniert.'");
  await submit(page);
  await until(page, listed("Verein"));
  const [{ dav }] = sent(api, "POST /accounts");
  assert.deepEqual([dav.address, dav.contactsAddress, dav.builtin], ["https://calendars.example.org/", "https://contacts.example.org/", false]);
}, { builtinServer: "unused" });

inBrowser("mail and calendars in one account share a login, or do not", "/settings/accounts/new", wide, async (page, api) => {
  await until(page, field(has));
  await pick(page, has, "both");
  await type(page, "E-Mail-Adresse", "neu@example.org");
  await type(page, password, "geheim");
  await click(page, "Suchen"); // by the address of the mail
  await until(page, `${field(address)}.value === "https://calendars.example.org/"`);
  assert.equal(sent(api, "POST /accounts/calendar-server")[0].of, "neu@example.org");
  assert.equal(await ask(page, `!!${field(own[0])}`), false);
  await ask(page, `${field("Die Anmeldung des Mailkontos verwenden")}.click()`);
  await type(page, own[0], "robin");
  await type(page, own[1], "other");
  for (const [i, host] of ["imap.example.org", "smtp.example.org"].entries()) {
    await ask(page, `(() => { const f = [...document.querySelectorAll("main fieldset")].filter((f) => /IMAP|SMTP/.test(f.querySelector("legend").innerText))[${i}].querySelector("input"); f.focus(); f.select(); })()`);
    await page.type(host);
  }
  await submit(page);
  await until(page, listed("neu@example.org"));
  const [created] = sent(api, "POST /accounts");
  assert.deepEqual([created.password, created.davPassword, created.dav.mailLogin, created.dav.username], ["geheim", "other", false, "robin"]);
  await until(page, `${box("neu@example.org")}.innerText.includes("Kalender und Kontakte: Aktuell")`); // its state comes after it
}, { builtinServer: "none" });

inBrowser("a server that keeps the data elsewhere gets the login there only if the user allows it", "/settings/accounts/new", wide, async (page, api) => {
  await until(page, field(has));
  await pick(page, has, "dav");
  await type(page, address, "https://dav.example.net");
  await type(page, user, "robin");
  await type(page, password, "geheim");
  await submit(page);
  await until(page, `${alert}?.includes("p12.data.example.net")`);
  assert.deepEqual(api.accounts.map((a) => a.id), [1, 2, 3]);
  await click(page, "p12.data.example.net erlauben");
  await until(page, at("/settings/accounts"));
  assert.deepEqual(sent(api, "POST /accounts").map((a) => a.dav.alsoTo), [undefined, ["https://p12.data.example.net"]]);
}, { builtinServer: "none" });

inBrowser("calendars are switched on for an account with mail, and the password is needed again", "/settings/accounts/1", wide, async (page, api) => {
  await until(page, field(has));
  assert.equal(await ask(page, `${field(password)}.required`), false);
  await pick(page, has, "both");
  await type(page, address, "https://dav.example.org");
  await until(page, `${field(password)}.required && ${said("Gib das Passwort noch einmal ein")}`);
  await type(page, password, "geheim");
  await submit(page);
  await until(page, listed("Personal"));
  const [change] = sent(api, "PATCH /accounts/1");
  assert.deepEqual([change.password, change.dav.mailLogin, change.dav.address], ["geheim", true, "https://dav.example.org"]);
});

inBrowser("another address for the calendars needs the password again, another name does not", "/settings/accounts/91", wide, async (page) => {
  await until(page, `${field(address)}?.value === "https://dav.example.org/"`);
  await type(page, "Name des Kontos", "Verein");
  assert.equal(await ask(page, `${field(password)}.required`), false);
  await type(page, address, "https://other.example.org/");
  await until(page, `${field(password)}.required`);
  await type(page, address, "https://dav.example.org/calendars"); // the same server
  await until(page, `!${field(password)}.required`);
}, { ownServer: "works" });

inBrowser("the form says what goes with the mail, and with the calendars", "/settings/accounts/1", wide, async (page) => {
  await until(page, field(has));
  await pick(page, has, "dav");
  await until(page, said("Ohne Mail vergisst Scrinium"));
  await pick(page, has, "both");
  await until(page, `!${said("Ohne Mail vergisst Scrinium")}`);
  assert.equal(await ask(page, `${field("E-Mail-Adresse")}.value`), "robin@example.org"); // still there
});

inBrowser("an account whose mail was taken away says nothing about mail", "/settings/accounts", wide, async (page, api) => {
  await until(page, `${box("Personal")}?.innerText.includes("Aktuell")`);
  await click(page, "Personal bearbeiten");
  await until(page, field(has));
  await pick(page, has, "dav");
  await type(page, address, "https://dav.example.org");
  await type(page, user, "robin");
  await type(page, password, "geheim");
  await submit(page);
  await until(page, `${listed("Personal")} && ${box("Personal")}.innerText.includes("robin · dav.example.org")`);
  await until(page, `${box("Personal")}.innerText.match(/Aktuell/g)?.length === 1`);
  assert.equal(sent(api, "PATCH /accounts/1")[0].mail, null);
});

inBrowser("the list: an account without mail has no addresses, no rules, and is not shared as a whole", "/settings/accounts", wide, async (page) => {
  await until(page, `${box("Scrinium")}?.innerText.includes("Aktuell")`);
  assert.equal(await ask(page, `${box("Scrinium")}.innerText.includes("robin · radicale:5232")`), true);
  assert.deepEqual(await ask(page, labels("Scrinium")), ["Reihenfolge von Scrinium", "Scrinium bearbeiten", "Pausieren", "Konto löschen"]);
  assert.ok((await ask(page, labels("Personal"))).length > 3);
});
for (const detail of ["senders", "rules"]) {
  inBrowser(`an account without mail has no page for ${detail}`, `/settings/accounts/90/${detail}`, wide, async (page) => {
    await until(page, said("Dieses Konto gibt es nicht"));
  });
}

inBrowser("trouble with one server says nothing about the other", "/calendar", wide, async (page) => {
  await until(page, "document.querySelector('main').innerText.includes('Team: Der Server hat die Anmeldung abgelehnt.')");
  assert.equal(await ask(page, "document.querySelector('main').innerText.includes('Scrinium: ')"), false);
  await click(page, "Einstellungen öffnen");
  await until(page, `${at("/settings/accounts/91")} && ${said("Der Server hat die Anmeldung abgelehnt.")}`);
  await click(page, "Zurück zu den Konten");
  await until(page, `${box("Team")}?.innerText.includes("Bearbeite das Konto, damit es weitergeht.") && ${box("Scrinium")}.innerText.includes("Aktuell")`);
  await until(page, `${nav}.querySelectorAll("[role=img]").length === 1`);
}, { ownServer: "stopped" });

inBrowser("with two accounts, a new calendar goes to the one in whose row the button is", "/calendar", wide, async (page, api) => {
  await click(page, "Neuer Kalender in Team");
  await until(page, dialog);
  assert.equal(await ask(page, `!!${dialog}.querySelector("select")`), false); // there is nothing left to ask
  await ask(page, `${dialog}.querySelector("input:not([type=checkbox]):not([type=radio])").focus()`);
  await page.type("Training");
  await ask(page, `${dialog}.querySelector("form").requestSubmit()`);
  await until(page, `!${dialog} && document.querySelector("nav [role=group][aria-label=Team] span[title=Training]")`);
  assert.equal(sent(api, "POST /calendars")[0].accountId, 91);
}, { ownServer: "works" });

inBrowser("the calendar settings list what each account has", "/settings/calendar", wide, async (page) => {
  const part = (name) => `document.querySelector('main section[aria-label="${name}"]')`;
  // Calendars and address books come one after the other. Team has one of each.
  await until(page, `${part("Scrinium")}?.innerText.includes("Zuletzt abgeglichen") && ${part("Scrinium")}.querySelectorAll("li").length > 2 && ${part("Team")}?.querySelectorAll("li").length === 2`);
  assert.equal(await ask(page, `${part("Scrinium")}.querySelectorAll("li").length > ${part("Team")}.querySelectorAll("li").length`), true);
}, { ownServer: "works" });
inBrowser("without such an account, they lead to a new one", "/settings/calendar", wide, async (page) => {
  await click(page, "Konto hinzufügen");
  await until(page, `${at("/settings/accounts/new")} && ${field(has)}`);
}, { login: false });

inBrowser("in English", "/settings/accounts/new", wide, async (page) => {
  await until(page, field("What the account has"));
  await pick(page, "What the account has", "both");
  await until(page, `${field("Address for contacts")} && ${field("Use the login of the mail account")}`);
}, { language: "en" });

for (const what of ["dav", "both"]) {
  inBrowser(`the form with ${what} fits on a phone`, "/settings/accounts/new", phone, async (page) => {
    await until(page, field(has));
    await pick(page, has, what);
    await until(page, field(address));
    assert.equal(await ask(page, "document.documentElement.scrollWidth - innerWidth"), 0);
    assert.deepEqual(await ask(page, tooSmall(48)), []);
  }, { builtinServer: "none" });
}

/** The accounts as the settings list them, and the handle of one of them. */
const names = "[...document.querySelectorAll('main li h2')].map((h) => h.innerText).join()";
const handle = (name) => `button("Reihenfolge von ${name}")`;
const middleOf = (page, element) => ask(page, `(() => { const r = (${element}).getBoundingClientRect(); return [r.x + r.width / 2, r.y + r.height / 2]; })()`);
const inColumn = `[...folders().querySelectorAll("[role=group]")].map((g) => g.ariaLabel).filter((n) => ["Personal", "Work", "Club"].includes(n)).join()`;

/** The state of each account makes its box higher, so nothing is measured before. */
const settled = `${names} === "Personal,Work,Club,Scrinium" && [...document.querySelectorAll("main li")].every((li) => li.innerText.includes("Aktuell"))`;

inBrowser("the order: with the mouse, and everything follows it", "/settings/accounts", { ...wide, height: 1200 }, async (page, api) => {
  await until(page, settled);
  const [x, y] = await middleOf(page, handle("Personal"));
  const [, below] = await middleOf(page, handle("Club"));
  await page.mouse(["move", x, y], ["down", x, y], ["move", x, y + 8], ["move", x, below]);
  await until(page, `${names} === "Work,Personal,Club,Scrinium"`); // not below the middle of the next one yet
  await page.mouse(["move", x, below + 80]);
  await until(page, `${names} === "Work,Club,Personal,Scrinium"`);
  assert.deepEqual(sent(api, "PUT /accounts/order"), []);
  // Escape gives up.
  await page.press("Escape");
  await until(page, `${names} === "Personal,Work,Club,Scrinium" && !document.querySelector("[data-held]")`);
  await page.mouse(["up", x, below + 80]);
  assert.deepEqual(sent(api, "PUT /accounts/order"), []);

  await page.mouse(["move", x, y], ["down", x, y], ["move", x, y + 8], ["move", x, below + 80], ["up", x, below + 80]);
  await until(page, `${names} === "Work,Club,Personal,Scrinium" && !document.querySelector("[data-held], [role=menu]")`); // it was no click
  await happens(() => sent(api, "PUT /accounts/order").length === 1);
  assert.deepEqual(sent(api, "PUT /accounts/order"), [{ ids: [2, 3, 1, 90] }]);
  await page.reload();
  await until(page, `${names} === "Work,Club,Personal,Scrinium"`);
  await page.run(`(history.pushState(null, "", "/"), dispatchEvent(new Event("popstate")))`);
  await until(page, `folders() && ${inColumn} === "Work,Club,Personal"`);
});

inBrowser("the order: with a finger, which also scrolls the page along", "/settings/accounts", phone, async (page, api) => {
  await until(page, settled);
  const [x, y] = await middleOf(page, handle("Personal"));
  await page.fingers([[x, y]], [[x, y + 10]], [[x, 835]]); // at the lower edge
  await until(page, `${names} === "Work,Club,Scrinium,Personal"`);
  await page.fingers([]);
  await happens(() => sent(api, "PUT /accounts/order").length === 1);
  assert.deepEqual(sent(api, "PUT /accounts/order"), [{ ids: [2, 3, 90, 1] }]);
});

inBrowser("the order: with the menu, for whom dragging is no way", "/settings/accounts", wide, async (page, api) => {
  await until(page, `${names} === "Personal,Work,Club,Scrinium"`);
  await click(page, "Reihenfolge von Personal");
  await until(page, "button('Nach oben')?.disabled");
  await click(page, "Nach unten");
  await until(page, `${names} === "Work,Personal,Club,Scrinium" && document.activeElement.ariaLabel === "Reihenfolge von Personal"`);
  await happens(() => sent(api, "PUT /accounts/order").length === 1);
  assert.deepEqual(sent(api, "PUT /accounts/order"), [{ ids: [2, 1, 3, 90] }]);
});

inBrowser("one account alone has no order", "/settings/accounts", wide, async (page) => {
  await until(page, `${names} === "Personal"`);
  assert.equal(await ask(page, `!!${handle("Personal")}`), false);
}, { accounts: 1, login: false });

inBrowser("the button that deletes an account is red, and next to the others", "/settings/accounts", { ...wide, language: "en-GB" }, async (page) => {
  await until(page, "button('Delete account') && button('Share Personal')");
  const [share, trash] = await ask(page, "['Share Personal', 'Delete account'].map((n) => button(n)).map((b) => ({ top: b.getBoundingClientRect().top, left: b.getBoundingClientRect().left, right: b.getBoundingClientRect().right, colour: getComputedStyle(b).backgroundColor }))");
  assert.equal(trash.top, share.top);
  assert.ok(trash.left - share.right < 10, `${trash.left - share.right}`);
  assert.equal(trash.colour, "rgb(181, 71, 58)");
}, { language: "en" });
});
