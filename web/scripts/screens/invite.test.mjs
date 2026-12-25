// The page behind an invitation to Scrinium in a real browser, with a made-up API. See browser.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, inBrowser, phone, tooSmall, until, wide } from "../browser.mjs";
import { at, field, onlyOnThePage, sent, type } from "../settings.mjs";
import { answer, never, words } from "../writing.mjs";

const nobody = { loggedOut: true };
const says = (what) => `document.body.innerText.includes(${JSON.stringify(what)})`;
const title = (what) => `heading() === ${JSON.stringify(what)}`;
const form = (name) => `${title(`Hallo, ${name}`)} && ${field("Passwort noch einmal")}`;
const clean = "location.pathname === '/invite' && location.hash === '' && !location.href.includes('#')";
/** Opens the page as a click on the link does: from the start, with everything loaded again. */
async function follow(page, fragment) {
  await page.run(`location.hash = ${JSON.stringify(fragment)}`);
  await page.reload();
}
async function choose(page, password = "a long password") {
  await type(page, "Passwort", password);
  await type(page, "Passwort noch einmal", password);
}
/** Asks the made-up server from this browser, as another window does. */
const elsewhere = (page, path, body) => page.run(`fetch("/api/v1${path}", { method: "POST", body: ${JSON.stringify(JSON.stringify(body))} }).then((r) => r.status)`);

describe("the page of an invitation", { concurrency: 4 }, () => {
inBrowser("choosing a password logs in, and the link is gone", "/invite", wide, async (page, api) => {
  const token = api.invite("anna");
  await follow(page, token);
  await until(page, form("anna"));
  assert.deepEqual(sent(api, "POST /invite/name").at(-1), { token });
  await page.reload(); // looking at it does not use it
  await until(page, `${form("anna")} && document.activeElement === ${field("Passwort")}`);
  // What the browser stores the password under.
  assert.equal(await ask(page, "document.querySelector('input[autocomplete=username]').value"), "anna");
  await type(page, "Passwort", "a long password");
  await type(page, "Passwort noch einmal", "a long passwort");
  await page.press("Enter");
  await until(page, `${field("Passwort noch einmal")}.validationMessage === "Die beiden Passwörter sind nicht gleich."`);
  assert.deepEqual(sent(api, "POST /invite"), []);
  await choose(page);
  await page.press("Enter");

  const welcome = `${title("Willkommen, anna")} && ${clean} && button("Passkey hinzufügen")`;
  await until(page, welcome);
  assert.deepEqual(sent(api, "POST /invite"), [{ token, password: "a long password" }]);
  await onlyOnThePage(page, api, token);
  await page.reload();
  await until(page, welcome);
  const length = await page.run("history.length");
  await click(page, "Jetzt nicht");
  await until(page, `${at("/")} && button("Neue Nachricht")`);
  assert.equal(await page.run("history.length"), length); // the page has made room for the mail
  await onlyOnThePage(page, api, token);
  assert.equal(await ask(page, `document.documentElement.outerHTML.includes(${JSON.stringify(token)})`), false);
}, nobody);

const made = `navigator.credentials.create = async ({ publicKey }) => {
  window.madeFor = publicKey.user.name;
  if (window.refusePasskey) throw new DOMException("no", "NotAllowedError");
  const data = new ArrayBuffer(8);
  return { rawId: data, response: { clientDataJSON: data, getAuthenticatorData: () => data, getPublicKey: () => data, getPublicKeyAlgorithm: () => -7 } };
};`;
inBrowser("right after, there can be a passkey", "/invite", { ...phone, before: made }, async (page, api) => {
  await follow(page, api.invite("anna"));
  await until(page, form("anna"));
  await choose(page);
  await click(page, "Speichern und anmelden");
  await until(page, "button('Passkey hinzufügen')");
  await page.run("window.refusePasskey = true");
  await click(page, "Passkey hinzufügen");
  await until(page, "document.querySelector('main [role=alert]')?.innerText.startsWith('Das wurde abgebrochen')");
  await page.run("window.refusePasskey = false");
  await click(page, "Passkey hinzufügen");
  await until(page, `${at("/")} && document.querySelector("[role=status].fixed")?.innerText.includes("Der Passkey ist hinzugefügt.")`);
  assert.equal(await page.run("window.madeFor"), "anna");
  assert.equal(sent(api, "POST /auth/passkeys").length, 1);
  assert.deepEqual(sent(api, "POST /auth/confirm"), []);
}, nobody);

inBrowser("where there can be no passkeys, it leads right into Scrinium", "/invite", wide, async (page, api) => {
  await follow(page, api.invite("anna"));
  await until(page, form("anna"));
  await choose(page);
  await page.press("Enter");
  await until(page, `${at("/")} && button("Neue Nachricht")`);
}, { ...nobody, noPasskeys: true });

const ended = {
  "has expired": () => "expired".padEnd(43, "x"), // the server does not know it any more
  "was used": async (page, api) => {
    const token = api.invite("anna");
    assert.equal(await elsewhere(page, "/invite", { token, password: "a long password" }), 200);
    await elsewhere(page, "/auth/logout");
    return token;
  },
  "was replaced": (_page, api) => {
    const token = api.invite("anna");
    api.invite("anna");
    return token;
  },
};
for (const [what, make] of Object.entries(ended)) {
  inBrowser(`a link that ${what} says that it is over, and not why`, "/invite", wide, async (page, api) => {
    const token = await make(page, api);
    const asked = sent(api, "POST /invite/name").length;
    await follow(page, token);
    const over = `${title("Diese Einladung funktioniert nicht mehr")} && ${says("Sie ist abgelaufen, wurde schon benutzt oder durch eine neuere ersetzt. Bitte einen Administrator von Scrinium um eine neue.")} && ${clean}`;
    await until(page, over);
    await onlyOnThePage(page, api, token);
    // Every wrong link counts as a failed login, so it is asked once for each time it is opened.
    assert.ok(sent(api, "POST /invite/name").length <= asked + 2);
    await page.reload();
    await until(page, over);
    await click(page, "Zu Scrinium");
    await until(page, `${at("/")} && button("Anmelden")`);
  }, nobody);
}

inBrowser("a link that is over while someone chooses a password", "/invite", phone, async (page, api) => {
  await follow(page, api.invite("anna"));
  await until(page, form("anna"));
  api.invite("anna");
  await choose(page);
  await page.press("Enter");
  await until(page, `${title("Diese Einladung funktioniert nicht mehr")} && ${clean}`);
}, nobody);

for (const fragment of ["", "half", "x".repeat(42), "x".repeat(44), "%E0%A4%A", `/${"x".repeat(43)}`]) {
  inBrowser(`a broken link asks nobody: "#${fragment}"`, "/invite", wide, async (page, api) => {
    await follow(page, fragment);
    await until(page, title("Dieser Link ist nicht vollständig"));
    assert.deepEqual(sent(api, "POST /invite/name"), []);
    // The whole one can be put into the same window.
    await page.run(`location.hash = ${JSON.stringify(`${api.invite("anna")}.`)}`); // some messengers take a full stop along
    await until(page, form("anna"));
  }, nobody);
}

inBrowser("someone who is locked learns it, and whoever tried too often waits", "/invite", wide, async (page, api) => {
  const token = api.invite("grandpa");
  await follow(page, token);
  await until(page, `${title("Du kannst dich gerade nicht anmelden")} && ${says("Dein Benutzer ist gesperrt. Ein Administrator von Scrinium kann ihn entsperren.")}`);
  api.people.find((u) => u.name === "grandpa").locked = false;
  await click(page, "Noch einmal versuchen");
  await until(page, form("grandpa"));
}, nobody);
inBrowser("too many wrong links", "/invite", wide, async (page, api) => {
  await follow(page, api.invite("anna"));
  await until(page, `${says("Versuche es in 30 Sekunden noch einmal.")} && button("Noch einmal versuchen")`);
}, { ...nobody, tooManyAttempts: true });

inBrowser("with someone else logged in, it says who, and stores what they have written first", "/m/1001", { ...wide, ...never }, async (page, api) => {
  await answer(page);
  api.setDown(true); // so that the text only stays in this window
  await page.run(`setTimeout(() => location.assign("/invite#${api.invite("anna")}")), 1`);
  await page.until("location.pathname === '/invite' && document.body.innerText.includes('nicht erreichbar')");
  api.setDown(false);
  assert.ok(!api.drafts[0]?.text.includes(words));
  await page.reload();
  await until(page, `${title("Du bist angemeldet als robin")} && ${says("Diese Einladung ist für anna.")}`);
  await click(page, "Abmelden und weiter");
  await until(page, form("anna"));
  const stored = api.asked.findIndex((a) => a.startsWith("PUT /drafts/") && a.includes(words));
  assert.ok(stored >= 0 && stored < api.asked.indexOf("POST /auth/logout"), "not stored before");
  await choose(page);
  await page.press("Enter");
  await until(page, title("Willkommen, anna"));
});

inBrowser("a draft that cannot be stored keeps its user logged in", "/m/1001", { ...wide, ...never }, async (page, api) => {
  await answer(page);
  api.setDown(true);
  await page.run(`setTimeout(() => location.assign("/invite#${api.invite("anna")}")), 1`);
  await page.until("location.pathname === '/invite' && document.body.innerText.includes('nicht erreichbar')");
  api.setDown(false);
  await page.reload();
  await until(page, "button('Abmelden und weiter')");
  api.setDown(true);
  await click(page, "Abmelden und weiter");
  await until(page, "document.querySelector('main [role=alert]')?.innerText.includes('weil ein Entwurf nicht gespeichert ist')");
  api.setDown(false);
  assert.ok(!api.asked.includes("POST /auth/logout"));
  await click(page, "Zu Scrinium"); // the invitation can wait
  await until(page, `${at("/")} && button("Neue Nachricht")`);
});

inBrowser("someone who logs in elsewhere meanwhile is not pushed out", "/invite", wide, async (page, api) => {
  await follow(page, api.invite("anna"));
  await until(page, form("anna"));
  await elsewhere(page, "/auth/login", { name: "tom", password: "geheim" });
  await choose(page);
  await page.press("Enter");
  await until(page, title("Du bist angemeldet als tom"));
  assert.deepEqual(sent(api, "POST /invite"), []);
}, nobody);

inBrowser("one's own invitation needs no logging out", "/invite", wide, async (page, api) => {
  await follow(page, api.invite("robin"));
  await until(page, form("robin"));
  await choose(page);
  await page.press("Enter");
  await until(page, title("Willkommen, robin"));
  assert.ok(!api.asked.includes("POST /auth/logout"));
});

for (const width of [320, 390, 768, 1440]) {
  inBrowser(`everything fits and is large enough at ${width} px`, "/invite", { width, height: 560 }, async (page, api) => {
    const fits = async (what) => {
      assert.equal(await ask(page, "document.documentElement.scrollWidth <= innerWidth && document.querySelector('main').scrollWidth <= innerWidth"), true, what);
      assert.deepEqual(await ask(page, tooSmall(width < 768 ? 48 : 44)), [], what);
      assert.equal(await ask(page, "document.querySelector('main img').getBoundingClientRect().top + document.querySelector('main').scrollTop >= 0"), true, what); // the start can be reached
      assert.equal(await ask(page, "all('main').length + all('h1').length"), 2, what);
    };
    await until(page, "heading()");
    await fits("incomplete");
    await follow(page, api.invite("anna"));
    await until(page, form("anna"));
    await fits("form");
    await choose(page);
    await page.press("Enter");
    await until(page, title("Willkommen, anna"));
    await fits("welcome");
  }, nobody);
}
});
