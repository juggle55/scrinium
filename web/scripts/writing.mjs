// What the tests of the form for writing have in common.

import assert from "node:assert/strict";
import { ask, click, until } from "./browser.mjs";

/** Nothing is stored by itself, so that only what leads away from the form can do it. */
export const never = { before: "window.scriniumSaveDelay = 1e8;" };
/** Everything is stored at once. */
export const atOnce = { before: "window.scriniumSaveDelay = 0;" };

export const field = "document.querySelector('[data-compose] textarea')";
export const loaded = "document.querySelectorAll('[data-list] li[data-message]').length > 0";
export const path = (p) => `location.pathname === ${JSON.stringify(p)}`;
export const alert = "document.querySelector('[data-compose] [role=alert]')";
export const notice = "document.querySelector('[role=status].fixed')?.innerText";
export const words = "This must not get lost.";

/** Answers a message, and writes something. */
export async function answer(page, { type = words } = {}) {
  await until(page, "button('Antworten') && !button('Antworten').disabled");
  await click(page, "Antworten");
  await until(page, `document.activeElement === ${field}`);
  await page.type(type);
}
export const stored = async (page, api, id = 1, text = words) => {
  const end = Date.now() + 30_000;
  while (!api.drafts.find((d) => d.id === id)?.text.includes(text)) {
    assert.ok(Date.now() < end, "not stored");
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
};
/** Closes the form with its own button. A notice has one with the same name, which is there before the form is. */
export async function closeForm(page) {
  const button = "document.querySelector('[data-compose] form button[aria-label=Schließen]')"; // letters: the tests run with the German interface
  await until(page, `visible(${button})`);
  await ask(page, `${button}.click()`);
}
/** Opens an address as a link would, without loading the page again. */
export const visit = (page, to, state = null) => ask(page, `(history.pushState(${JSON.stringify(state)}, "", ${JSON.stringify(to)}), dispatchEvent(new PopStateEvent("popstate")), 1)`);

/** Chooses files as the picker of the browser does. */
export const choose = (page, names) =>
  ask(page, `(() => {
    const data = new DataTransfer();
    ${JSON.stringify(names)}.forEach((name) => data.items.add(new File(["made up"], name)));
    const input = document.querySelector('[data-compose] input[type=file]');
    input.files = data.files;
    input.dispatchEvent(new Event("change", { bubbles: true }));
  })()`);
/** Waits until the browser has asked in its own words, which may be told a moment later. */
export const hasAsked = async (page) => {
  const end = Date.now() + 30_000;
  while (page.questions().length === 0) {
    assert.ok(Date.now() < end, "the browser has not asked");
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
  assert.deepEqual(page.questions(), ["beforeunload"]);
};
