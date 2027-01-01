// The line between a list and what is open next to it. screens.test.mjs runs this, in the same process.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, happens, inBrowser, phone, until, wide } from "../browser.mjs";

const line = "document.querySelector('[role=separator][tabindex]')";
const list = "Math.round(document.querySelector('[data-list]').clientWidth)";
const rows = "document.querySelectorAll('[data-list] li').length > 0 && !!" + line;
const stored = "localStorage.getItem('scrinium.listWidth')";
/** How many buttons stick out of the bars next to the list. */
const beyond = `(() => { const m = document.querySelector("main"); return [...m.querySelectorAll("[role=toolbar] button")].filter((b) => !b.closest(".overflow-x-auto") && b.checkVisibility() && b.getBoundingClientRect().right > m.getBoundingClientRect().right + 0.6).length; })()`;
/** Where to take the line. */
const place = (page) => ask(page, `(() => { const r = ${line}.getBoundingClientRect(); return [Math.round(r.x + r.width / 2), 500]; })()`);
const is = (page, width) => until(page, `${list} === ${width}`);
async function pull(page, by, last = "up") {
  const [x, y] = await place(page);
  await page.mouse(["move", x, y], ["down", x, y], ["move", x + by / 2, y], ["move", x + by, y]);
  if (last === "up") {
    await page.mouse(["up", x + by, y]);
  }
  return [x, y];
}

describe("the width of the list", { concurrency: 4 }, () => {
inBrowser("a mouse pulls the line, and the width stays", "/inbox/m/1001", wide, async (page, api) => {
  await until(page, rows);
  await is(page, 400);
  await pull(page, 120);
  await is(page, 520);
  assert.equal(await ask(page, stored), "32.5");
  assert.equal(await ask(page, `${line}.getAttribute("aria-valuenow")`), "520");
  // It is the same in the search and for the contacts, and after loading the page again.
  await page.goto(`${await page.run("location.origin")}/contacts/1`);
  await until(page, rows);
  await is(page, 520);
  await page.reload();
  await until(page, rows);
  await is(page, 520);
  await page.goto(`${await page.run("location.origin")}/search`);
  await until(page, line);
  await is(page, 520);
  // A double click brings the usual one back.
  const [x, y] = await place(page);
  await page.mouse(["move", x, y], ["down", x, y], ["up", x, y], ["down", x, y], ["up", x, y]);
  await is(page, 400);
  assert.equal(await ask(page, stored), null);
  // It stays after logging out.
  await pull(page, -40);
  await is(page, 360);
  api.endSession();
  await until(page, "document.querySelector('input[type=password]')");
  assert.equal(await ask(page, stored), "22.5");
});

inBrowser("the line stops at its limits, also over a message with a page of its own", "/inbox/m/1002", wide, async (page) => {
  await until(page, `${rows} && !!document.querySelector("iframe")`);
  const [x, y] = await pull(page, 500, "");
  // 1440 without the rail and the folders, and without what the message needs.
  await until(page, `Math.round(document.querySelector("main").getBoundingClientRect().width) === 448`);
  assert.ok((await ask(page, list)) > 600);
  await page.mouse(["move", 10, y], ["up", 10, y]);
  await is(page, 288);
  assert.ok(x > 0);
});

inBrowser("Escape gives up, and a click changes nothing", "/inbox/m/1001", wide, async (page) => {
  await until(page, rows);
  const [x, y] = await pull(page, 100, "");
  await is(page, 500);
  await page.press("Escape");
  await is(page, 400);
  await page.mouse(["move", x + 200, y], ["up", x + 200, y]);
  await is(page, 400);
  await page.mouse(["down", x, y], ["up", x, y]);
  assert.equal(await ask(page, stored), null);
  assert.equal(await ask(page, "location.pathname"), "/inbox/m/1001"); // Escape has not closed the message
});

inBrowser("the keyboard moves the line", "/inbox/m/1001", wide, async (page) => {
  await until(page, rows);
  await ask(page, `${line}.focus()`);
  await page.press("ArrowRight");
  await page.press("ArrowRight");
  await is(page, 432);
  await page.press("ArrowLeft");
  await is(page, 416);
  await page.press("Home");
  await is(page, 288);
  await page.press("End");
  await until(page, `${list} === Number(${line}.getAttribute("aria-valuemax"))`);
  await page.press("Enter");
  await is(page, 400);
});

inBrowser("a finger pulls the line", "/inbox/m/1001", { width: 1024, height: 768, finger: true }, async (page) => {
  await until(page, rows);
  const from = await ask(page, list);
  const [x, y] = await place(page);
  await page.fingers([[x, y]], [[x + 40, y]], [[x + 90, y]], []);
  await is(page, from + 90);
  assert.equal(await ask(page, stored), String((from + 90) / 16));
});

inBrowser("a small window makes the list smaller for a while", "/inbox/m/1001", wide, async (page) => {
  await until(page, rows);
  await pull(page, 200);
  await is(page, 600);
  await page.resize({ width: 1000 });
  await until(page, `${list} < 600 && Math.round(document.querySelector("main").getBoundingClientRect().width) === 408`);
  await page.resize({ width: 800 });
  await until(page, `${list} < 340 && ${list} >= 288 && document.documentElement.scrollWidth <= innerWidth`);
  // The buttons above a message and above the form have enough room.
  assert.equal(await ask(page, beyond), 0);
  await page.resize(phone);
  await until(page, `!${line}`);
  await page.resize(wide);
  await is(page, 600);
  // Today's events need room, too, and the form for writing has what the message had.
  await page.resize({ width: 1700 });
  await until(page, "!!document.querySelector('[data-today]')");
  await is(page, 600);
  await page.press("r");
  await until(page, "document.activeElement?.closest('[data-compose]')"); // it takes the focus, and keys would go there
  await is(page, 600);
  // Also with the widest list that there can be.
  await ask(page, `${line}.focus()`);
  await page.press("End");
  await until(page, `${list} === Number(${line}.getAttribute("aria-valuemax"))`);
  assert.equal(await ask(page, beyond), 0);
});

inBrowser("phones have no line", "/", phone, async (page, api) => {
  await until(page, "document.querySelectorAll('[data-list] li').length > 0");
  await happens(() => api.asked.length > 0);
  assert.equal(await ask(page, `!!${line}`), false);
  assert.equal(await ask(page, "document.querySelector('[data-list]').getBoundingClientRect().width"), 390);
});

inBrowser("contacts have it only where one is next to the list", "/contacts/1", { width: 900, height: 800 }, async (page) => {
  await until(page, "!!document.querySelector('[data-panel]')");
  assert.equal(await ask(page, `!!${line}`), false);
  await page.resize({ width: 1100 });
  await until(page, line);
});
});
