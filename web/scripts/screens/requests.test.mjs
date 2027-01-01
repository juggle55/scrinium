// How often the page asks the server. See browser.mjs. Whether something was missed is tested in missed.test.ts.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, happens, inBrowser, phone, quiet, until, wide } from "../browser.mjs";
import { loaded } from "../writing.mjs";

/**
 * What was asked for more than once, and how often. Lists of messages do not count: in development, React puts each page together
 * twice, and a list that goes gives its request up. What is done as soon as a page is there is done twice,
 * too, such as asking in the settings who is logged in.
 */
const twice = (api, from = 0) => {
  const times = new Map();
  api.files.slice(from).filter((f) => f.startsWith("/api/v1/") && !/\/(events\?page|visibility|auth\/me|refresh$|messages\?|views\/)/.test(f)).forEach((f) => times.set(f, (times.get(f) ?? 0) + 1));
  return [...times].filter(([, n]) => n > 1).map(([what, n]) => `${n} x ${what}`);
};
const count = (api, from, what) => api.asked.slice(from).filter((a) => a === what).length;
/** Longer than events are collected for. */
const settled = async (api) => {
  await new Promise((resolve) => setTimeout(resolve, 700));
  await quiet(api);
};

describe("requests", { concurrency: 4 }, () => {
/** What the server does not announce, so that it is loaded again when someone comes back to the window. */
const unannounced = ["GET /auth/me", "GET /auth/second-factor", "GET /drafts", "GET /auth/sessions", "GET /notifications", "GET /status", "GET /admin/users", "GET /admin/backups", "GET /image-senders"];
/** As if someone had been elsewhere. */
const comeBack = (page) => ask(page, "(document.dispatchEvent(new Event('visibilitychange')), window.dispatchEvent(new Event('visibilitychange')), 1)");

for (const [path, size] of [
  ["/", wide], ["/", phone], ["/mailbox/100", wide], ["/drafts", wide], ["/later", wide], ["/outbox", wide], ["/search", wide], ["/calendar/week/2026-12-24", wide],
  ["/calendar/month/2026-12-24", phone], ["/contacts", wide], ["/contacts/1", wide], ["/contacts", phone], ["/tasks", wide], ["/tasks/today", phone],
  ["/settings", wide], ["/settings/accounts/1", wide], ["/settings/calendar", wide], ["/settings/contacts", wide], ["/settings/security", wide], ["/settings/users", wide],
]) {
  inBrowser(`${path} asks for everything once, and for nothing when someone comes back to it, at ${size.width} px`, path, size, async (page, api) => {
    await settled(api);
    assert.ok(api.asked.includes("GET /preferences"));
    assert.deepEqual(twice(api), []);
    const before = api.asked.length;
    await comeBack(page);
    await settled(api);
    assert.deepEqual(api.asked.slice(before).filter((a) => a.startsWith("GET ") && !unannounced.includes(a)), []);
  });
}

inBrowser("without a live connection, it loads everything again when someone comes back", "/contacts", wide, async (page, api) => {
  await settled(api);
  // As if it never came: a proxy can hold it back.
  await ask(page, "(window.EventSource = class extends EventTarget { close() {} }, dispatchEvent(new PageTransitionEvent('pagehide', { persisted: true })), dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true })), 1)");
  await settled(api);
  const before = api.asked.length;
  await comeBack(page);
  await settled(api);
  assert.equal(count(api, before, "GET /contacts"), 1);
});

inBrowser("a connection that says nothing any more is noticed when someone comes back", "/contacts", wide, async (page, api) => {
  await until(page, "document.body.innerText.includes('Anna Bennett')");
  await settled(api);
  api.silence(); // the phone has slept, and nobody has told the browser that the connection is gone
  api.contacts.find((c) => c.name === "Anna Bennett").name = "Anna Changed";
  api.publish("contacts.changed", {});
  await settled(api);
  assert.equal(await ask(page, "document.body.innerText.includes('Anna Changed')"), false);
  await comeBack(page);
  await until(page, "document.body.innerText.includes('Anna Changed')");
});

inBrowser("what happens while the page is loaded is not missed", "/", wide, async (page, api) => {
  await until(page, loaded);
  await settled(api);
  // The connection goes, and comes back, and nothing has happened.
  let before = api.asked.length;
  await ask(page, "(dispatchEvent(new PageTransitionEvent('pagehide', { persisted: true })), dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true })), 1)");
  await settled(api);
  assert.equal(count(api, before, "GET /outbox") + count(api, before, "GET /mailboxes"), 0);
  // This time, something has.
  before = api.asked.length;
  await ask(page, "(dispatchEvent(new PageTransitionEvent('pagehide', { persisted: true })), 1)");
  await happens(() => api.connected() === 0);
  api.messages.push({ ...api.messages.find((m) => m.mailboxId === 100), id: 900001, subject: "While you were away", receivedAt: "2026-12-24T07:59:00.000Z", seen: false });
  api.publish("mailbox.changed", { accountId: 1, mailboxId: 100 });
  await ask(page, "(dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true })), 1)");
  await until(page, "subjects()[0] === 'While you were away'");
  await settled(api);
  assert.equal(count(api, before, "GET /outbox"), 1);
});

inBrowser("many events at once ask for the same only once or twice", "/", wide, async (page, api) => {
  await until(page, loaded);
  await settled(api);
  const before = api.asked.length;
  for (let i = 0; i < 4; i++) {
    for (const accountId of [1, 2, 3]) {
      api.publish("account.status", { accountId, state: i % 2 ? "idle" : "syncing" });
      api.publish("calendar.status", {});
      api.publish("calendar.changed", {});
      api.publish("outbox.changed", {});
    }
    await new Promise((resolve) => setTimeout(resolve, 20));
  }
  await settled(api);
  for (const what of ["GET /outbox", "GET /calendars", "GET /accounts"]) {
    const times = count(api, before, what);
    assert.ok(times >= 1 && times <= 3, `${times} x ${what}`);
  }
});

inBrowser("a sync that finds nothing asks for nothing", "/", wide, async (page, api) => {
  await until(page, loaded);
  await settled(api);
  for (const accountId of [1, 2, 3]) {
    api.publish("account.status", { accountId, state: "idle", lastSuccess: "2026-12-24T07:00:00Z" });
  }
  await settled(api);
  const before = api.asked.length;
  for (let i = 0; i < 12; i++) {
    api.publish("account.status", { accountId: 1 + (i % 3), state: "idle", lastSuccess: `2026-12-24T07:${10 + i}:00Z` });
  }
  await settled(api);
  assert.deepEqual(api.asked.slice(before), []);
});
});
