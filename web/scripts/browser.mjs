// What the tests in a real browser have in common: a page with an API of its own, and
// ways to ask and to click.

import assert from "node:assert/strict";
import { after, before, test } from "node:test";
import { Chrome, findChrome, slow } from "./chrome.mjs";
import { engine, OtherBrowser, Silent, Unable } from "./otherBrowsers.mjs";
import { Safari } from "./safari.mjs";
import { serve } from "./screens.mjs";

const path = engine ? undefined : findChrome();
const skip = engine || path || process.env.SCRINIUM_TEST_BROWSER ? false : "there is no Chrome or Chromium";
let chrome, server;
before(async () => {
  if (!skip) {
    [chrome, server] = await Promise.all([engine === "safari" ? Safari.start() : engine ? OtherBrowser.start() : Chrome.start(path), serve()]);
  }
});
after(async () => {
  await Promise.all([chrome?.close(), server?.close()]);
});

export const phone = { width: 390, height: 844 };
export const wide = { width: 1440 };

/** In milliseconds. Nothing takes that long, unless it never ends. Without it, nobody would know which test that is. */
const timeout = 240_000;

/** A test with a page of its own. */
export function inBrowser(name, at, size, run, options) {
  test(name, { skip, timeout }, async (t) => {
    try {
      await once(t, at, size, run, options);
    } catch (err) {
      // While several windows drag something, Firefox now and then leaves a movement of the mouse without an answer for ever.
      if (engine !== "firefox" || !(err instanceof Silent)) {
        throw err;
      }
      t.diagnostic(`begins again, because ${err.message}`);
      await once(t, at, size, run, options);
    }
  });
}

async function once(t, at, size, run, options) {
  let page, api;
  try {
    ({ page, api } = await server.open(chrome, at, size, options));
  } catch (err) {
    if (err instanceof Unable) {
      t.skip(`${engine}: ${err.message}`);
      return;
    }
    throw err;
  }
  try {
    await run(page, api);
    assert.deepEqual(page.complaints().filter((c) => !api.missing && !api.missed.length || !c.includes("a page is missing")), []);
  } catch (err) {
    if (err instanceof Unable) {
      await page.close();
      t.skip(`${engine}: ${err.message}`);
      return;
    }
    if (err instanceof Silent) {
      chrome.leave(page);
      throw err;
    }
    // Why a page has not come is only in its console.
    const why = page.complaints().filter((c) => c.includes("a page is missing"));
    if (why.length > 0 && api.missed.length === 0) {
      err.message += `\n${why.join("\n")}`;
    }
    // What went wrong counts, and not what it does to closing the page.
    await page.close().catch(() => {});
    throw err;
  }
  await page.close();
}

/** Helpers that run on the page. A thing is visible if it takes up room and nothing hides it. */
const helpers = `
  window.visible = (el) => !!el && el.checkVisibility({ visibilityProperty: true }) && el.getBoundingClientRect().width > 1;
  window.all = (selector) => [...document.querySelectorAll(selector)].filter(visible);
  // The one with exactly this name, or else one that begins with it.
  const named = (says) => all("button, a[href]").find((b) => (b.getAttribute("aria-label") ?? b.innerText).split("\\n").some((line) => says(line.trim())));
  window.button = (name) => named((line) => line === name) ?? named((line) => line.startsWith(name));
  window.rail = () => all("nav").find((n) => n.getAttribute("aria-label") === "Hauptmen\\u00fc");
  window.folders = () => all("nav").find((n) => n.getAttribute("aria-label") === "Ordner");
  window.current = (nav) => [...(nav?.querySelectorAll("[aria-current=page]") ?? [])].map((b) => (b.getAttribute("aria-label") ?? (b.title || b.querySelector("span[title]")?.title || b.innerText)).split(",")[0]).join("|");
  window.subjects = () => all("[data-list] li[data-message]").map((li) => li.querySelector("button > span:nth-child(2)").innerText);
  window.heading = () => all("h1").map((h) => h.innerText).join("|");
  true`;
const withHelpers = "(window.visible || (" + `(() => { ${helpers.replace(/true$/, "")} })()` + ", true))";
/** Asks the page, which may have been loaded again. */
export const ask = async (page, expression) => {
  await page.run(withHelpers);
  return page.run(expression);
};
/** The helpers are asked for each time: the page may be loaded again while this waits. */
export const until = (page, expression) => page.until(expression, withHelpers);
/** Waits for something outside of the page, such as a request that the page does not wait for. */
export async function happens(what) {
  const end = Date.now() + 30_000;
  while (!what()) {
    assert.ok(Date.now() < end, String(what));
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}
/** Waits until the page asks the server for nothing more, such as after it was opened. */
export async function quiet(api) {
  for (let asked = -1; asked !== api.asked.length; ) {
    asked = api.asked.length;
    await new Promise((resolve) => setTimeout(resolve, slow ? 1500 : 250));
  }
}
/** A time as the page shows it, as an expression or as it is expected: a Mac leaves out "Uhr" and the comma after the day. */
export const time = (expression) => `((${expression}) ?? "").replace(/\\s/g, " ").replace(/\\b(Mo|Di|Mi|Do|Fr|Sa|So)\\.,/g, "$1.").replace(" Uhr", "")`;
/** Clicks what has this name, as soon as it can be used. */
export const click = async (page, name) => {
  const button = `button(${JSON.stringify(name)})`;
  do {
    await until(page, `${button} && !${button}.disabled`);
    // It may have been drawn again since, or be gone for a moment.
  } while (!(await page.run(`(() => { const b = ${button}; const can = !!b && !b.disabled; if (can) b.click(); return can; })()`)));
};
const middle = (page, element) => ask(page, `(() => { const r = (${element}).getBoundingClientRect(); return [r.x + r.width / 2, r.y + r.height / 2]; })()`);
/** Clicks as a mouse or a finger does, in the middle of something. */
export const press = async (page, element) => page.clickAt(...(await middle(page, element)));
/** Picks something up with the mouse. */
export async function pickUp(page, element) {
  const [x, y] = await middle(page, element);
  // The first steps say that this is no click.
  await page.mouse(["move", x, y], ["down", x, y], ["move", x + 4, y + 3], ["move", x + 12, y + 6]);
}
/** Moves what was picked up to the middle of something, and stays there. */
export async function carry(page, element) {
  const [x, y] = await middle(page, element);
  await page.mouse(["move", x - 3, y], ["move", x, y]);
}
/** Lets go of it there. */
export const letGo = async (page, element) => page.mouse(["up", ...(await middle(page, element))]);
export const drawer = "document.querySelector('dialog[open] [data-drawer]')";

/** Asks for everything that can be clicked and is smaller than this. Give each of them `least` pixels.
 * Links in a sentence,
 * and what is next to a larger target that does the same, do not count. */
export const tooSmall = (least) =>
  `all("button, a[href], select").filter((b) => {
    const r = b.getBoundingClientRect();
    const box = b.closest("[data-list] ul, [data-list] [role=group]")?.getBoundingClientRect();
    let around = b.parentElement;
    while (around && !/auto|scroll/.test(getComputedStyle(around).overflowY)) around = around.parentElement;
    const seen = around?.getBoundingClientRect();
    if (seen && (r.bottom > seen.bottom - 1 || r.top < seen.top + 1)) return false; // half scrolled away
    if ("also" in b.dataset) return false;
    if (b.disabled || r.bottom > innerHeight - 1 || r.top < 1 || r.right > innerWidth - 1 || (box && r.right > box.right)) return false;
    const reach = ${least} / 2 - 1;
    const [x, y] = [r.x + r.width / 2, r.y + r.height / 2];
    return [[0, -reach], [0, reach], ...(r.width < ${least} ? [[-reach, 0], [reach, 0]] : [])].some(([dx, dy]) => {
      const hit = document.elementFromPoint(x + dx, y + dy);
      return hit && !b.contains(hit) && !(hit.closest("[data-floating]"));
    });
  }).map((b) => (b.ariaLabel ?? b.innerText).trim().slice(0, 40) + " " + Math.round(b.getBoundingClientRect().width) + "x" + Math.round(b.getBoundingClientRect().height))`;
