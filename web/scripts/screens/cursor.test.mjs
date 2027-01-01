// What the mouse looks like. See browser.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, inBrowser, quiet, until, wide } from "../browser.mjs";

/**
 * What can be clicked, without the finger, and what cannot, with it. Events that say nothing and
 * handles to pull have their own, and for links, WebKit says that it chooses by itself.
 */
const wrong = `(() => {
  const own = /grab|resize|not-allowed/;
  const name = (e) => e.tagName + " " + (e.ariaLabel ?? e.innerText ?? "").slice(0, 30) + ": " + getComputedStyle(e).cursor;
  const can = all("button, a[href], summary, select, input[type=checkbox], input[type=radio], [role=option]");
  return [
    ...can.filter((e) => !e.disabled && getComputedStyle(e).cursor !== "pointer" && !(e.href && getComputedStyle(e).cursor === "auto") && !own.test(getComputedStyle(e).cursor) && !e.classList.contains("cursor-default")),
    ...can.filter((e) => e.disabled && getComputedStyle(e).cursor === "pointer"),
  ].map(name);
})()`;

describe("the cursor", { concurrency: 4 }, () => {
for (const path of ["/", "/m/1001", "/calendar/week/2026-12-24", "/calendar/month/2026-12-24", "/contacts/1", "/tasks", "/settings/accounts/1", "/settings/appearance", "/settings/rules", "/settings/about", "/search"]) {
  inBrowser(`what can be clicked on ${path} shows the finger`, path, wide, async (page, api) => {
    await until(page, "document.querySelector('main')");
    await quiet(api);
    assert.ok(await ask(page, "all('button').length > 5"));
    assert.deepEqual(await ask(page, wrong), []);
    // A text and a field for it do not.
    assert.deepEqual(await ask(page, "all('p, h1, h2, input[type=text], input[type=search], textarea').filter((e) => !e.closest('button, a, label, summary') && getComputedStyle(e).cursor === 'pointer').map((e) => e.outerHTML.slice(0, 80))"), []);
  });
}

inBrowser("while an event is pulled, the hand that holds it stays, also over others", "/calendar/week/2026-12-24", wide, async (page, api) => {
  const event = "document.querySelector('[data-view] [data-event=\"5:\"]')";
  await until(page, event);
  await quiet(api);
  const [x, y] = await ask(page, `(() => { const r = ${event}.getBoundingClientRect(); return [r.x + r.width / 2, r.y + 8]; })()`);
  await page.mouse(["down", x, y], ["move", x + 4, y + 8], ["move", x, y + 90]);
  await until(page, "document.querySelector('.cursor-grabbing')");
  assert.deepEqual(await ask(page, "[...new Set([...document.querySelectorAll('.cursor-grabbing button')].map((b) => getComputedStyle(b).cursor))]"), ["grabbing"]);
  await page.mouse(["up", x, y]);
});
});
