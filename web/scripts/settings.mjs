// What the tests of the settings have in common. The browser is German there.

import assert from "node:assert/strict";
import { ask, until } from "./browser.mjs";

/** The areas by their addresses, as the browser shows them. */
export const areas = {
  accounts: "Konten", mail: "Lesen und Schreiben", calendar: "Kalender und Kontakte", appearance: "Darstellung", notifications: "Benachrichtigungen", shared: "Mit dir geteilt", security: "Sicherheit", encryption: "Verschl\u00fcsselung", users: "Benutzer", advanced: "Erweitert", app: "App", about: "\u00dcber Scrinium",
};
export const nav = `all("nav").find((n) => n.getAttribute("aria-label") === "Einstellungen")`;
export const dialog = "document.querySelector('dialog[open]')";
export const entry = (path) => `document.querySelector('[data-entry="${path}"]')`;
/** The field with this name. */
export const field = (name) => `[...document.querySelectorAll("main label")].find((l) => (l.querySelector(":scope > span") ?? l).innerText.trim() === ${JSON.stringify(name)})?.querySelector("input, select, textarea")`;
export const at = (path) => `location.pathname === ${JSON.stringify(path)}`;
export const open = (id) => `heading() === ${JSON.stringify(areas[id])}`;

/** Types into a field instead of what is there, as the user does. */
export async function type(page, name, text) {
  await until(page, field(name));
  await ask(page, `(() => { const f = ${field(name)}; f.focus(); f.select(); })()`);
  await page.type(text);
  await until(page, `${field(name)}.value === ${JSON.stringify(text)}`);
}
/** Picks one of a list of values. */
export const pick = (page, name, value) =>
  ask(page, `(() => { const f = ${field(name)}; Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, "value").set.call(f, ${JSON.stringify(value)}); f.dispatchEvent(new Event("change", { bubbles: true })); })()`);
/** The bodies of the requests that start like this. */
export const sent = (api, start) => api.asked.filter((a) => a.startsWith(`${start} {`)).map((a) => JSON.parse(a.slice(start.length)));
export const discard = (page) => ask(page, `[...${dialog}.querySelectorAll("button")].find((b) => b.innerText === "Verwerfen").click()`);
export const stay = async (page) => {
  await ask(page, `[...${dialog}.querySelectorAll("button")].find((b) => b.innerText === "Abbrechen").click()`);
  await until(page, `!${dialog}`);
};

/** The token of an invitation is on the page, but in nothing that is stored or sent. */
export async function onlyOnThePage(page, api, token) {
  const kept = await page.run("(async () => JSON.stringify([location.href, history.state, { ...localStorage }, { ...sessionStorage }, document.cookie, document.title, await caches?.keys?.(), await indexedDB.databases()]))()");
  assert.ok(!kept.includes(token), kept);
  assert.ok(!api.addresses.some((a) => a.includes(token)));
  // Nor in a field, which some browsers keep over a restart.
  assert.equal(await ask(page, `[...document.querySelectorAll("input, textarea")].some((f) => f.value.includes(${JSON.stringify(token)}))`), false);
}
