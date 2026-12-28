// The pages in front of Scrinium in a real browser, with a made-up API: what the login shows and says, and
// how all of them look at each width. What an invitation and the first user do is in files of their own.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, inBrowser, phone, tooSmall, until, wide } from "../browser.mjs";
import { at, field, sent, type } from "../settings.mjs";

const nobody = { loggedOut: true };
const name = field("Benutzername");
const password = field("Passwort");
const alert = "document.querySelector('main [role=alert]')";
const says = (what) => `${alert}?.innerText.includes(${JSON.stringify(what)})`;
const inside = `${at("/")} && !!button("Neue Nachricht")`;
/** The box is above the button, and what describes the fields. */
const pointsToIt = `[${name}, ${password}].every((f) => f.getAttribute("aria-describedby").split(" ").includes(${alert}.id))
  && ${alert}.getBoundingClientRect().bottom <= button("Anmelden").getBoundingClientRect().top && !!${alert}.querySelector("svg")`;
async function logIn(page, secret) {
  await type(page, "Benutzername", "robin");
  await type(page, "Passwort", secret);
  await page.press("Enter");
}
/** What a device does that has a passkey. window.device says which: an id, or the name of an error. */
const device = `
  PublicKeyCredential.isConditionalMediationAvailable = async () => false;
  navigator.credentials.get = async () => {
    if (window.device.endsWith("Error")) throw new DOMException("no", window.device);
    const data = new ArrayBuffer(8);
    return { rawId: new TextEncoder().encode(window.device).buffer, response: { clientDataJSON: data, authenticatorData: data, signature: data, userHandle: data } };
  };
  window.device = "right";`;

describe("the login", { concurrency: 4 }, () => {
inBrowser("a wrong password, and then the right one", "/", wide, async (page, api) => {
  await until(page, `heading() === "Anmelden" && document.activeElement === ${name}`);
  assert.equal(await ask(page, `!${alert} && !${name}.hasAttribute("aria-describedby")`), true);
  await logIn(page, "wrong password");
  await until(page, `${says("Benutzername oder Passwort ist falsch.")} && ${pointsToIt}`);
  assert.deepEqual(await ask(page, `[${name}.value, ${password}.value]`), ["robin", ""]);
  await type(page, "Passwort", "the right password");
  await page.press("Enter");
  await until(page, inside);
  assert.deepEqual(sent(api, "POST /auth/login").map((b) => b.password), ["wrong password", "the right password"]);
}, nobody);

inBrowser("too many attempts say how long to wait", "/", phone, async (page) => {
  await logIn(page, "a long password");
  await until(page, `${says("Versuche es in 30 Sekunden noch einmal.")} && ${pointsToIt}`);
}, { ...nobody, tooManyAttempts: true });

inBrowser("no server", "/", wide, async (page) => {
  await until(page, name);
  await page.run("window.fetch = () => Promise.reject(new TypeError('no network'))");
  await logIn(page, "a long password");
  await until(page, `!!${alert}?.innerText && ${pointsToIt}`);
  assert.equal(await ask(page, says("falsch")), false);
}, nobody);

inBrowser("the password can be shown, and is hidden again before it is sent", "/", wide, async (page, api) => {
  await type(page, "Passwort", "wrong password");
  const kind = `${password}.type`;
  assert.equal(await ask(page, kind), "password");
  // Its name is only what is above it, without that of the button.
  assert.equal(await ask(page, `${password}.labels[0].innerText.trim()`), "Passwort");
  await page.press("Tab");
  assert.equal(await ask(page, "document.activeElement.ariaLabel"), "Passwort anzeigen");
  await page.press("Enter");
  await until(page, `${kind} === "text" && ${password}.value === "wrong password" && document.activeElement.ariaLabel === "Passwort verbergen"`);
  assert.deepEqual(sent(api, "POST /auth/login"), []); // it does not send the form
  await click(page, "Passwort verbergen");
  await until(page, `${kind} === "password"`);
  await click(page, "Passwort anzeigen");
  await type(page, "Benutzername", "robin");
  await page.press("Enter");
  await until(page, `${says("falsch")} && ${kind} === "password"`);
}, nobody);

inBrowser("with a passkey", "/", { ...phone, before: device }, async (page) => {
  await until(page, `document.querySelector("main form").innerText.includes("oder")`);
  await page.run("window.device = 'wrong'");
  await click(page, "Mit einem Passkey anmelden");
  await until(page, `${says("Dieser Passkey wurde nicht angenommen.")} && ${pointsToIt}`);
  await page.run("window.device = 'NotAllowedError'");
  await click(page, "Mit einem Passkey anmelden");
  await until(page, says("Das wurde abgebrochen"));
  await page.run("window.device = 'right'");
  await click(page, "Mit einem Passkey anmelden");
  await until(page, `${at("/")} && !${password} && document.querySelector("nav")`);
}, nobody);

inBrowser("without passkeys, there is no \"or\"", "/", { ...wide, before: "delete window.PublicKeyCredential;" }, async (page) => {
  await until(page, password);
  assert.equal(await ask(page, `!button("Mit einem Passkey anmelden") && !document.querySelector("main form").innerText.includes("oder")`), true);
}, nobody);
});

const pages = {
  login: ["Anmelden", "/", nobody],
  invitation: ["Hallo, anna", "/invite", nobody, async (page, api) => {
    await page.run(`location.hash = ${JSON.stringify(api.invite("anna"))}`);
    await page.reload();
  }],
  "first user": ["Scrinium einrichten", "/", { setupCode: "7KQF-M2XR-9TBD" }],
};
const line = "Mail, Kalender und Kontakte an einem Ort";

describe("the pages in front at each width", { concurrency: 4 }, () => {
for (const [what, [title, path, options, open]] of Object.entries(pages)) {
  for (const [width, height, dark] of [[390, 844, false], [390, 844, true], [768, 1024, false], [1024, 768, true], [1440, 900, false], [1440, 900, true]]) {
    inBrowser(`the ${what} at ${width} px${dark ? ", dark" : ""}`, path, { width, height, dark }, async (page, api) => {
      await open?.(page, api);
      await until(page, `document.querySelector("h1")?.innerText === ${JSON.stringify(title)} && all("img").every((i) => i.complete && i.naturalWidth > 0)`);
      const halves = width >= 1024;
      const seen = await ask(page, `(() => {
        const card = document.querySelector("form").getBoundingClientRect();
        const lines = all("main p").filter((p) => p.innerText === ${JSON.stringify(line)});
        return {
          logos: all("img").map((i) => new URL(i.src).pathname), lines: lines.length,
          beside: lines[0]?.getBoundingClientRect().right <= card.left, above: innerWidth < 1024 && lines[0]?.getBoundingClientRect().bottom <= card.top,
          parts: all("main ul li").length, sideways: document.documentElement.scrollWidth > innerWidth,
          note: document.body.innerText.includes("Noch kein Zugang?"),
        };
      })()`);
      assert.deepEqual(seen, { logos: ["/icon.svg"], lines: 1, beside: halves, above: !halves, parts: halves ? 3 : 0, sideways: false, note: what === "login" });
      assert.deepEqual(await ask(page, tooSmall(44)), []);
      // All of it can be reached, also when it is higher than the window.
      const last = `[...document.querySelectorAll("form button")].at(-1)`;
      await ask(page, `${last}.scrollIntoView({ block: "center" })`);
      assert.equal(await ask(page, `(() => { const r = ${last}.getBoundingClientRect(); return r.top >= 0 && r.bottom <= innerHeight; })()`), true);
    }, options);
  }
}
});
