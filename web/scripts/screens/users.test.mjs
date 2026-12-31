// Users in the settings, for administrators, in a real browser with a made-up API. See browser.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, inBrowser, phone, until, wide } from "../browser.mjs";
import { at, dialog, discard, entry, field, nav, onlyOnThePage, open, sent, stay, type } from "../settings.mjs";

const text = "document.querySelector('main').innerText";
const says = (what) => `${text}.includes(${JSON.stringify(what)})`;
/** The names and what stands below them. In front of each is its first letter. */
const rows = `[...document.querySelectorAll("main li")].map((li) => li.innerText.split("\\n").slice(1))`;
const row = (name) => `${rows}.find(([n]) => n === ${JSON.stringify(name)})?.[1]`;
const link = "document.querySelector('[data-invitation] .select-all')?.innerText";
/** The buttons of the page, without the one that leads back. */
const buttons = "[...document.querySelectorAll('main section button')].filter(visible).map((b) => b.innerText.trim())";
const check = (page, name) => ask(page, `[...document.querySelectorAll("main label")].find((l) => l.innerText.trim() === ${JSON.stringify(name)}).querySelector("input").click()`);
/** Waits for the question who is there, and answers it. */
async function confirm(page) {
  await until(page, `${dialog}?.querySelector("input[type=password]")`);
  await ask(page, `${dialog}.querySelector("input[type=password]").focus()`);
  await page.type("geheim");
  await page.press("Enter");
  await until(page, `!${dialog}`);
}
/** Chooses a password for someone. */
async function choose(page, password = "a long password") {
  await type(page, "Passwort für den Benutzer", password);
  await type(page, "Dasselbe Passwort noch einmal", password);
}

describe("users in the settings", { concurrency: 4 }, () => {
for (const size of [phone, wide]) {
  inBrowser(`only administrators have the area, at ${size.width} px`, "/settings/users/2", size, async (page, api) => {
    // The address is one that no area has.
    await until(page, size === phone ? "heading() === 'Einstellungen'" : open("accounts"));
    assert.equal(await ask(page, `${nav}.innerText.includes("Benutzer")`), false);
    assert.ok(!api.asked.some((a) => a.includes("/admin/")));
  }, { admins: ["tom"] });
}

inBrowser("the list says who is what, and leads to their pages and back", "/settings/users", wide, async (page) => {
  await until(page, row("robin"));
  assert.deepEqual(await ask(page, `${rows}.map(([n]) => n)`), ["anna", "grandpa", "lucy", "robin", "tom"]);
  assert.match(await ask(page, row("robin")), /^du · Administrator · zuletzt hier: /);
  assert.match(await ask(page, row("anna")), /^zuletzt hier: /);
  assert.equal(await ask(page, row("grandpa")), "gesperrt");
  assert.match(await ask(page, row("lucy")), /^eingeladen bis /);
  await ask(page, `${entry("/settings/users/2")}.click()`);
  await until(page, `${at("/settings/users/2")} && heading() === "anna" && document.activeElement === document.querySelector("h1") && current(${nav}) === "Benutzer"`);
  await page.reload();
  await until(page, "heading() === 'anna'");
  await click(page, "Zurück zu den Benutzern");
  await until(page, `${open("users")} && document.activeElement === ${entry("/settings/users/2")}`);
});

for (const path of ["/settings/users/99", "/settings/users/nothing"]) {
  inBrowser(`${path} says that there is none`, path, wide, (page) => until(page, says("Diesen Benutzer gibt es nicht, oder nicht mehr.")));
}

inBrowser("creating with an invitation: the link is shown once", "/settings/users", wide, async (page, api) => {
  await click(page, "Benutzer hinzufügen");
  await until(page, `document.activeElement === ${field("Benutzername")}`);
  await page.type("emily");
  await click(page, "Konten"); // not created yet
  await until(page, `${dialog}?.innerText.includes("Der Benutzer ist noch nicht angelegt.")`);
  await stay(page);
  await click(page, "Benutzer anlegen");
  await until(page, link);
  assert.deepEqual(sent(api, "POST /admin/users"), [{ name: "emily", admin: false }]); // an ordinary user needs no confirmation
  const shown = await ask(page, link);
  assert.match(shown, /^https:\/\/mail\.example\.org\/invite#[\w-]{43}$/);
  assert.ok(await ask(page, `${says("Einladung für emily")} && ${says("Scrinium verschickt ihn nicht. Er funktioniert einmal, bis 31.12.2026, 09:")}`), await ask(page, text));
  assert.equal(await ask(page, "document.activeElement.innerText"), "Einladung für emily");
  await onlyOnThePage(page, api, shown.split("#")[1]);

  // What is said about it does not have the link, because it stays when the page is left.
  await ask(page, "(navigator.clipboard.writeText = async (text) => { window.copied = text; }, 1)");
  await click(page, "Link kopieren");
  await until(page, "document.querySelector('[role=status].fixed').innerText.includes('Der Link ist kopiert.')");
  assert.equal(await ask(page, "copied"), shown);
  await click(page, "Fertig");
  await until(page, `${open("users")} && ${row("emily")}?.startsWith("eingeladen bis")`);
  await ask(page, `${entry("/settings/users/6")}.click()`);
  await until(page, "heading() === 'emily' && button('Neue Einladung')");
  assert.equal(await ask(page, link), undefined);
}, { confirmFirst: true });

inBrowser("an administrator is created with a password, after a confirmation", "/settings/users/new", phone, async (page, api) => {
  await type(page, "Benutzername", "anna");
  await check(page, "Administrator");
  await check(page, "Mit einem Passwort, das du wählst");
  await choose(page);
  await click(page, "Benutzer anlegen");
  await confirm(page);
  // The name is taken. What was entered is still there.
  await until(page, "document.querySelector('main [role=alert]')?.innerText === 'Es gibt schon einen Benutzer mit diesem Namen.'");
  await type(page, "Benutzername", "emily");
  await click(page, "Benutzer anlegen");
  await until(page, says("emily kann sich jetzt anmelden, mit dem Passwort, das du gewählt hast."));
  assert.deepEqual(sent(api, "POST /admin/users").at(-1), { name: "emily", admin: true, password: "a long password" });
  assert.equal(sent(api, "POST /auth/confirm").length, 1);
  assert.equal(await ask(page, link), undefined);
  await click(page, "Fertig");
  await until(page, `${row("emily")}?.startsWith("Administrator")`);
}, { confirmFirst: true });

inBrowser("without an address, the page says why there are no invitations", "/settings/users/new", wide, async (page, api) => {
  await until(page, `${says("SCRINIUM_PUBLIC_URL")} && ${field("Passwort für den Benutzer")}`);
  assert.equal(await ask(page, says("Mit einer Einladung")), false);
  await type(page, "Benutzername", "emily");
  await choose(page);
  await page.press("Enter");
  await until(page, says("emily kann sich jetzt anmelden"));
  await click(page, "Fertig");
  await ask(page, `${entry("/settings/users/2")}.click()`);
  await until(page, `heading() === "anna" && ${says("SCRINIUM_PUBLIC_URL")}`);
  assert.equal(await ask(page, "!!button('Neue Einladung')"), false);
  await click(page, "Passwort zurücksetzen");
  await until(page, field("Passwort für den Benutzer"));
  await choose(page, "another password");
  await page.press("Enter");
  await until(page, says("Das alte Passwort von anna gilt nicht mehr"));
  assert.deepEqual(sent(api, "POST /admin/users/2/password"), [{ removePasskeys: false, removeSecondFactor: false, password: "another password" }]);
}, { publicUrl: false });

inBrowser("someone without the app gets in again", "/settings/users/2", wide, async (page, api) => {
  await until(page, says("meldet sich in zwei Schritten an"));
  await click(page, "Passwort zurücksetzen");
  await check(page, "Auch die Anmeldung in zwei Schritten ausschalten");
  await click(page, "Passwort zurücksetzen");
  await until(page, `${link} && !${says("meldet sich in zwei Schritten an")}`);
  assert.deepEqual(sent(api, "POST /admin/users/2/password"), [{ removePasskeys: false, removeSecondFactor: true }]);
}, { users: { anna: "twoSteps", tom: "" } });

inBrowser("resetting a password asks who is there, and makes an invitation", "/settings/users/2", wide, async (page, api) => {
  await click(page, "Passwort zurücksetzen");
  await check(page, "Auch die Passkeys löschen");
  await click(page, "Zurück zu den Benutzern");
  await until(page, `${dialog}?.innerText.includes("Das Passwort ist noch nicht zurückgesetzt.")`);
  await stay(page);
  await click(page, "Passwort zurücksetzen");
  await until(page, `${dialog}?.querySelector("input[type=password]")`);
  await stay(page); // changed their mind
  assert.equal(await ask(page, "document.querySelector('main [role=alert]')"), null);
  await click(page, "Passwort zurücksetzen");
  await confirm(page);
  await until(page, `${link} && ${says("Das alte Passwort von anna gilt nicht mehr")} && ${says("eingeladen bis")}`);
  assert.deepEqual(sent(api, "POST /admin/users/2/password").at(-1), { removePasskeys: true, removeSecondFactor: false });
  const first = await ask(page, link);
  await onlyOnThePage(page, api, first.split("#")[1]);

  // Another one ends it. A minute later, nobody is asked again.
  await click(page, "Neue Einladung");
  await until(page, `${link} && ${link} !== ${JSON.stringify(first)}`);
  assert.equal(sent(api, "POST /auth/confirm").length, 1);
  // With a password from the administrator, the link would not work any more.
  await click(page, "Passwort zurücksetzen");
  await check(page, "Mit einem Passwort, das du wählst");
  await choose(page);
  await page.press("Enter");
  await until(page, `${says("Das alte Passwort von anna gilt nicht mehr")} && ${link} === undefined`);
}, { confirmFirst: true });

inBrowser("locking, unlocking and the role", "/settings/users/2", phone, async (page, api) => {
  const what = "Mails werden weiter abgeglichen, und geplante Nachrichten gehen weiter raus.";
  await until(page, says(what)); // before it
  await click(page, "Sperren");
  await until(page, `button("Sperre aufheben") && ${says("anna ist gesperrt und kann sich nicht anmelden.")} && ${says(what)}`);
  assert.deepEqual(sent(api, "PUT /admin/users/2/locked"), [{ locked: true }]); // without a confirmation
  await click(page, "Sperre aufheben");
  await until(page, "button('Sperren')");
  await click(page, "Zum Administrator machen");
  await confirm(page);
  await until(page, "button('Rolle zurücknehmen')");
  await click(page, "Rolle zurücknehmen");
  await until(page, "button('Zum Administrator machen')");
  assert.deepEqual(sent(api, "PUT /admin/users/2/admin"), [{ admin: true }, { admin: true }, { admin: false }]);
}, { confirmFirst: true });

inBrowser("an invitation for someone who is locked says so", "/settings/users/3", wide, async (page) => {
  await click(page, "Neue Einladung");
  await until(page, `${link} && ${says("grandpa ist gesperrt und kann ihn erst benutzen, wenn du die Sperre aufhebst.")}`);
});

inBrowser("deleting says before and after what stays elsewhere", "/settings/users", wide, async (page, api) => {
  await until(page, entry("/settings/users/2"));
  await ask(page, `${entry("/settings/users/2")}.click()`);
  await click(page, "Benutzer löschen");
  const question = "document.querySelector('main [role=alert]')";
  await until(page, `${question}?.innerText.includes("anna löschen? Das lässt sich nicht rückgängig machen.") && ${question}.innerText.includes("Die Mails bleiben auf den Mailservern, Kalender und Kontakte auf dem Kalenderserver.")`);
  await click(page, "Behalten");
  await until(page, `!${question}`);
  assert.ok(!api.asked.includes("DELETE /admin/users/2"));
  await click(page, "Benutzer löschen");
  await until(page, question);
  await ask(page, `${question}.querySelector("button").click()`);
  await confirm(page);
  await until(page, `${says("anna ist gelöscht.")} && ${says("bleiben auf den Mailservern")} && heading() === "anna"`);
  await click(page, "Fertig");
  await until(page, `${open("users")} && ${row("tom")} && !${row("anna")}`);
  assert.equal(await page.run("history.length"), 3);
}, { confirmFirst: true });

inBrowser("the last administrator: nothing is offered that the server refuses", "/settings/users/1", wide, async (page) => {
  await until(page, says("robin ist der letzte Administrator, der sich anmelden kann."));
  assert.deepEqual(await ask(page, buttons), ["„Sicherheit“ öffnen"]);
  // Once there is another one, all of it is possible. Coming back to the window is enough to see it.
  await ask(page, `(history.pushState(null, "", "/settings/users/2"), dispatchEvent(new PopStateEvent("popstate")))`);
  await click(page, "Zum Administrator machen");
  await until(page, "button('Rolle zurücknehmen')");
  await page.run("history.back()");
  await until(page, "heading() === 'robin' && button('Rolle zurücknehmen')");
  assert.deepEqual(await ask(page, buttons), ["Rolle zurücknehmen", "„Sicherheit“ öffnen", "Sperren", "Benutzer löschen"]);
}, { admins: ["robin"] });

inBrowser("the last administrator who is someone else gets no invitation instead of a password", "/settings/users/5", wide, async (page, api) => {
  await until(page, "button('Rolle zurücknehmen')");
  api.people[0].invitedUntil = "2027-01-01T00:00:00Z"; // robin has no password any more, and is here with a passkey
  await ask(page, "(window.dispatchEvent(new Event('visibilitychange')), 1)");
  await until(page, says("tom ist der letzte Administrator"));
  assert.deepEqual(await ask(page, buttons), ["Neue Einladung", "Passwort zurücksetzen"]);
  await click(page, "Passwort zurücksetzen");
  await until(page, `${field("Passwort für den Benutzer")} && ${says("Darum gibt es dafür keine Einladung.")}`);
});

inBrowser("what another administrator does shows when someone comes back, and the role can be gone", "/settings/users", wide, async (page, api) => {
  const comeBack = () => ask(page, "(window.dispatchEvent(new Event('visibilitychange')), 1)");
  await until(page, row("anna"));
  api.people.find((u) => u.name === "anna").locked = true;
  await comeBack();
  await until(page, `${row("anna")}.includes("gesperrt")`);
  api.people[0].admin = false;
  await comeBack();
  await until(page, `${open("accounts")} && !${nav}.innerText.includes("Benutzer")`);
});

inBrowser("whoever has become an administrator sees the area when they open the settings", "/", wide, async (page, api) => {
  await until(page, "button('Neue Nachricht')");
  api.people[0].admin = true;
  await click(page, "Einstellungen");
  await until(page, `${open("accounts")} && ${nav}.innerText.includes("Benutzer")`);
}, { admins: ["tom"] });

inBrowser("someone who is gone meanwhile", "/settings/users/2", wide, async (page, api) => {
  // They go while the request is on its way. Before that, the page could notice it by itself,
  // because the live connection loads everything once more.
  const go = api.slowDown("PUT /admin/users/2/locked");
  await click(page, "Sperren");
  while (sent(api, "PUT /admin/users/2/locked").length === 0) {
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
  api.people.splice(1, 1);
  go();
  await until(page, says("Diesen Benutzer gibt es nicht, oder nicht mehr."));
});

inBrowser("giving one's own role back asks first, and the area goes away", "/settings/users/1", wide, async (page, api) => {
  await click(page, "Rolle zurücknehmen");
  await until(page, `${dialog}?.innerText.includes("Nur ein anderer Administrator kann dir die Rolle zurückgeben.")`);
  await stay(page);
  assert.deepEqual(sent(api, "PUT /admin/users/1/admin"), []);
  await click(page, "Rolle zurücknehmen");
  await until(page, dialog);
  await ask(page, `[...${dialog}.querySelectorAll("button")].find((b) => b.innerText === "Rolle zurücknehmen").click()`);
  await until(page, `${at("/settings")} && ${open("accounts")} && !${nav}.innerText.includes("Benutzer") && document.querySelector("[role=status].fixed").innerText.includes("kein Administrator mehr")`);
});

inBrowser("locking and deleting oneself end at the login", "/settings/users/1", wide, async (page) => {
  const login = "document.querySelector('input[autocomplete=\"current-password\"]') && !document.querySelector('nav')";
  await click(page, "Sperren");
  await until(page, `${dialog}?.innerText.includes("Du wirst sofort abgemeldet")`);
  await ask(page, `[...${dialog}.querySelectorAll("button")].find((b) => b.innerText === "Sperren").click()`);
  await until(page, login);
  await page.type("robin"); // the made-up server lets everyone in
  await ask(page, "document.querySelector('input[type=password]').focus()");
  await page.type("geheim");
  await page.press("Enter");
  await until(page, "button('Benutzer löschen')");
  await click(page, "Benutzer löschen");
  await until(page, "document.querySelector('main [role=alert]')");
  await ask(page, "document.querySelector('main [role=alert] button').click()");
  await until(page, `${login} && document.querySelector("main [role=status]").innerText.startsWith("robin ist gelöscht. ") && ${says("bleiben auf den Mailservern")}`);
});

for (const [backups, wanted, not] of [
  ["made", ["Scrinium kopiert seine Datenbank jede Nacht", "Letzte Sicherung: ", "74,3 MB"], "nicht genug Platz"],
  ["none", ["Es gibt noch keine Sicherung"], "Letzte Sicherung"],
  ["failed", ["Letzte Sicherung: ", "nicht genug Platz frei"], "noch keine Sicherung"],
  ["off", ["von selbst keine Sicherungen", "SCRINIUM_BACKUP_DIR"], "Letzte Sicherung"],
]) {
  inBrowser(`administrators see the backups: ${backups}`, "/settings/users", backups === "made" ? phone : wide, async (page) => {
    await until(page, wanted.map(says).join(" && "));
    assert.equal(await ask(page, says(not)), false);
  }, { backups });
}
});
