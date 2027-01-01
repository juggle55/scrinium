// A list with thousands of messages, of which only those on the screen are loaded. See browser.mjs. What a block is, is
// tested in blocks.test.ts.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, happens, inBrowser, phone, quiet, until, wide } from "../browser.mjs";
import { slow } from "../chrome.mjs";
import { notice } from "../writing.mjs";

const box = "document.querySelector('[data-list] ul').parentElement";
const subjects = `[...document.querySelectorAll("[data-list] li[data-message]")].filter((l) => { const r = l.getBoundingClientRect(), b = ${box}.getBoundingClientRect(); return r.bottom > b.top + 1 && r.top < b.bottom - 1; }).map((l) => l.querySelector("button > span:nth-child(2)").innerText)`;
const empty = `[...document.querySelectorAll("[data-list] li[data-empty]")].length`;
const height = `${box}.scrollHeight`;
const scroll = (page, to) => ask(page, `(${box}.scrollTop = ${to}, 1)`);
const row = "document.querySelector('[data-list] li').offsetHeight";
const pages = (api) => api.asked.length && api.files.filter((f) => f.startsWith("/api/v1/messages?"));
const many = { manyMessages: 5000, conversations: false };
const ready = `${subjects}.length > 5`;
/** How many messages are above Number n. */
const above = (api, n) => {
  const { receivedAt } = api.messages.find((m) => m.subject === `Number ${n}`);
  return api.messages.filter((m) => m.mailboxId === 100 && m.receivedAt > receivedAt).length;
};

describe("long lists", { concurrency: 4 }, () => {
for (const [name, size] of Object.entries({ "a computer": wide, "a phone": phone })) {
  inBrowser(`the list has its full length from the beginning, on ${name}`, "/mailbox/100", size, async (page, api) => {
    await until(page, `${ready} && ${height} > 5000 * 70`);
    const before = await ask(page, height);
    for (const share of [0.1, 0.35, 0.8, 0.5, 1, 0]) {
      await scroll(page, `(${height} - ${box}.clientHeight) * ${share}`);
      await until(page, `${ready} && ${empty} === 0`);
      assert.equal(await ask(page, height), before, `at ${share}`);
      assert.ok(Math.abs((await ask(page, `${box}.scrollTop / (${height} - ${box}.clientHeight)`)) - share) < 0.001);
    }
    // Only what was on the screen, and what is next to it.
    await quiet(api);
    const loaded = new Set(pages(api).map((f) => new URLSearchParams(f.split("?")[1]).get("before") ?? ""));
    assert.ok(loaded.size <= 14, String(loaded.size));
    assert.deepEqual((await ask(page, subjects)).slice(0, 1).map((s) => s.startsWith("Number")), [false]);
  }, many);
}

inBrowser("what is in between waits in grey, with its date, and nobody loads what is only passed", "/mailbox/100", wide, async (page, api) => {
  await until(page, `${height} > 5000 * 70`);
  await quiet(api);
  const before = pages(api).length;
  // As with a scroll bar that is pulled through all of it.
  await page.run(`(async () => { for (let i = 1; i <= 30; i++) { ${box}.scrollTop = ${height} * 0.6 * i / 30; await new Promise((r) => requestAnimationFrame(r)); if (i === 15) window.half = [document.querySelectorAll("[data-list] li[data-empty]").length, document.querySelector("[data-scroll-date]")?.innerText]; } })()`);
  const [grey, date] = await page.run("half");
  assert.ok(grey > 5, String(grey));
  assert.match(date, /^\d\d?\.\d\d?\.2026$/);
  await until(page, `${ready} && ${empty} === 0 && !document.querySelector("[data-scroll-date]")`);
  await quiet(api);
  // On a slow computer, the list rests between two pictures.
  assert.ok(pages(api).length - before <= (slow ? 32 : 4), String(pages(api).length - before));
}, many);

/** Scrolls as the wheel or a finger does, by so many steps of 100 pixels. */
const roll = (page, steps, what = "wheel") =>
  page.run(`(async () => { for (let i = 0; i < ${steps}; i++) { ${box}.dispatchEvent(new Event(${JSON.stringify(what)}, { bubbles: true })); ${box}.scrollTop += 100; await new Promise((r) => requestAnimationFrame(r)); } })()`);
const date = "document.querySelector('[data-scroll-date]')?.innerText";
for (const [name, size, what] of [["the wheel", wide, "wheel"], ["a finger", phone, "touchmove"]]) {
  inBrowser(`whoever scrolls with ${name} sees the date, but not for a little way, and not for long`, "/mailbox/100", size, async (page) => {
    await until(page, `${height} > 5000 * 70`);
    await page.run(`(window.dates = [], new MutationObserver(() => ${date} && dates.push(${date})).observe(document.body, { childList: true, subtree: true, characterData: true }))`);
    await roll(page, 3, what);
    await new Promise((resolve) => setTimeout(resolve, 300));
    assert.deepEqual(await ask(page, "dates"), []);
    await roll(page, 30, what);
    await until(page, `/^\\d\\d?\\.\\d\\d?\\.2026$/.test(${date})`);
    await until(page, `!${date}`);
    // At the end, it is above the button for writing.
    await scroll(page, `${height} - ${box}.clientHeight - 3000`);
    await until(page, `${ready} && ${empty} === 0 && !${date}`);
    await roll(page, 32, what);
    await until(page, date);
    const [low, button] = await ask(page, "[document.querySelector('[data-scroll-date]').getBoundingClientRect().bottom, document.querySelector('[data-floating]')?.getBoundingClientRect().top ?? innerHeight]");
    assert.ok(low <= button, `${low} and ${button}`);
    await until(page, `!${date}`);
    // What moves the list by itself shows nothing.
    await ask(page, "(dates.length = 0, 1)");
    await scroll(page, `${box}.scrollTop - 1000`);
    await until(page, `${ready} && ${empty} === 0`);
    await new Promise((resolve) => setTimeout(resolve, 200));
    assert.deepEqual(await ask(page, "dates"), []);
  }, many);
}

inBrowser("new messages and those that go leave the place alone", "/mailbox/100", wide, async (page, api) => {
  await until(page, `${height} > 5000 * 70`);
  await scroll(page, `${height} / 2`);
  await until(page, `${ready} && ${empty} === 0`);
  await quiet(api);
  const [seen, long] = await ask(page, `[${subjects}, ${height}]`);
  const inbox = api.messages.filter((m) => m.mailboxId === 100);
  api.messages.push({ ...inbox[0], id: 900001, subject: "Just now", receivedAt: "2026-12-24T07:59:00.000Z", seen: false });
  api.publish("mailbox.changed", { accountId: 1, mailboxId: 100 });
  await until(page, `${height} > ${long}`);
  await quiet(api);
  assert.deepEqual(await ask(page, subjects), seen);
  // One above goes, too.
  api.messages.splice(api.messages.findIndex((m) => m.subject === "Number 3"), 1);
  api.publish("mailbox.changed", { accountId: 1, mailboxId: 100 });
  await until(page, `${height} === ${long}`);
  await quiet(api);
  assert.deepEqual(await ask(page, subjects), seen);
  await scroll(page, 0);
  await until(page, `${subjects}[0] === "Just now"`);
}, many);

inBrowser("the keys: End leads to the last message, Home back to the first, and j goes on", "/mailbox/100", wide, async (page) => {
  await until(page, `${height} > 5000 * 70`);
  const focused = "document.activeElement.closest('li')?.querySelector('button > span:nth-child(2)').innerText";
  await ask(page, "document.querySelector('[data-list] li[data-message] button').focus()");
  await page.press("End");
  await until(page, `${focused} === "Number 5000"`);
  await page.press("ArrowUp");
  await until(page, `${focused} === "Number 4999"`);
  await page.press("Home");
  await until(page, `${box}.scrollTop < 5 && document.activeElement.closest('li')?.getAttribute("aria-posinset") === "1"`);
  await scroll(page, `${height} / 2`);
  await until(page, `${ready} && ${empty} === 0`);
  const second = await ask(page, `(() => { const l = [...document.querySelectorAll("[data-list] li[data-message]")].find((l) => l.querySelector("button > span:nth-child(2)").innerText === ${subjects}[2]); l.querySelector("button").click(); return Number(/\\d+/.exec(${subjects}[2])[0]); })()`);
  await until(page, `document.querySelector("main h1, main h2")?.innerText.includes("Number ${second}")`);
  for (let n = 1; n <= 3; n++) {
    await page.press("j");
    await until(page, `document.querySelector("main h1, main h2")?.innerText.includes("Number ${second + n}")`);
  }
}, many);

inBrowser("all between two messages are selected, also those that nobody has seen", "/mailbox/100", wide, async (page, api) => {
  await until(page, `${height} > 5000 * 70`);
  const check = (n, shift) => ask(page, `[...document.querySelectorAll("[data-list] li[data-message]")].find((l) => l.querySelector("button > span:nth-child(2)").innerText === "Number ${n}").querySelector("input").dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true, shiftKey: ${shift} }))`);
  const to = async (n) => {
    await scroll(page, `(${above(api, n)} - 3) * ${row}`);
    await until(page, `${subjects}.includes("Number ${n}")`);
  };
  await to(10);
  await check(10, false);
  await until(page, `document.querySelector("[data-list]").innerText.includes("1 ausgewählt")`);
  await to(709);
  await check(709, true);
  const all = above(api, 709) - above(api, 10) + 1;
  await until(page, `document.querySelector("[data-list]").innerText.includes("${all} ausgewählt")`);
  // Too many say so, instead of some of them looking like all.
  await to(4000);
  await check(4000, true);
  await until(page, `/höchstens 2\\.?000 Nachrichten/.test(${notice})`);
  assert.ok(await ask(page, `document.querySelector("[data-list]").innerText.includes("${all} ausgewählt")`));
}, many);

// Slow: the parts of the list take so long that the list has moved on meanwhile, and others are on the screen.
for (const late of [false, true]) {
inBrowser(`what was selected and deleted does not come back, also far from the screen${late ? ", on a slow line" : ""}`, "/mailbox/100", wide, async (page, api) => {
  await until(page, `${height} > 5000 * 70`);
  const check = (n, shift) => ask(page, `[...document.querySelectorAll("[data-list] li[data-message]")].find((l) => l.querySelector("button > span:nth-child(2)").innerText === "Number ${n}").querySelector("input").dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true, shiftKey: ${shift} }))`);
  const to = async (n) => {
    await scroll(page, `(${above(api, n)} - 3) * ${row}`);
    await until(page, `${subjects}.includes("Number ${n}")`);
  };
  await to(10);
  await check(10, false);
  await to(709);
  await check(709, true);
  await until(page, `/\\d{3} ausgewählt/.test(document.querySelector("[data-list]").innerText)`);
  const rows = `Math.round(${height} / ${row})`;
  const [before, gone] = [await ask(page, rows), above(api, 709) - above(api, 10) + 1];
  if (late) {
    await page.run(`{
      const { fetch } = window;
      window.fetch = async (...request) => {
        if (/messages\\?.*before=/.test(request[0].url ?? request[0])) {
          await new Promise((resolve) => setTimeout(resolve, 400));
        }
        return fetch(...request);
      };
    }`);
  }
  await page.press("#");
  await until(page, `${rows} === ${before - gone}`);
  await quiet(api);
  assert.equal(await ask(page, rows), before - gone);
  // Slowly upwards, past where they were.
  await scroll(page, `(${above(api, 710)} - 3) * ${row}`);
  await until(page, `${subjects}.includes("Number 9") && ${subjects}.includes("Number 710")`);
  assert.equal(await ask(page, rows), before - gone);
}, many);
}

// The page hears of the first answer only when the second one is there, as on a busy computer.
const twice = `{
  const { setTimeout, fetch } = window;
  const waiting = [];
  let holding = false, answers = 0;
  window.setTimeout = (run, ms, ...more) => setTimeout(() => (holding && !ms ? waiting.push(run) : run()), ms, ...more);
  window.fetch = async (...request) => {
    const list = /messages\\?mailbox=100/.test(request[0].url ?? request[0]);
    const answer = await fetch(...request);
    if (list && ++answers === 1) {
      holding = window.first = true;
    } else if (list && answers === 2) {
      setTimeout(() => {
        holding = false;
        window.both = true;
        waiting.splice(0).forEach((run) => run());
      }, 300);
    }
    return answer;
  };
}`;
inBrowser("a list has its full length also if it is loaded again before it is there", "/mailbox/100", { ...wide, before: twice }, async (page, api) => {
  await page.until("window.first");
  await new Promise((resolve) => setTimeout(resolve, 100));
  api.publish("mailbox.changed", { accountId: 1, mailboxId: 100 });
  await until(page, `window.both && ${ready}`);
  await until(page, `${height} > 5000 * 70`);
}, many);

inBrowser("a part that could not be loaded says so, and is tried again", "/mailbox/100", wide, async (page, api) => {
  await until(page, `${height} > 5000 * 70`);
  await quiet(api);
  api.setDown(true);
  await scroll(page, `${height} / 2`);
  await until(page, `[...document.querySelectorAll("[data-list] button")].some((b) => b.innerText === "Noch einmal")`);
  assert.ok(await ask(page, `${empty} > 5`));
  api.setDown(false);
  await ask(page, `[...document.querySelectorAll("[data-list] button")].find((b) => b.innerText === "Noch einmal").click()`);
  await until(page, `${ready} && ${empty} === 0`);
}, many);

inBrowser("a search goes on at its end, as nobody knows how much it finds", "/search", wide, async (page) => {
  await until(page, "document.querySelector('input[type=search], [data-list] input')");
  await ask(page, "document.querySelector('[data-list] input').focus()");
  await page.type("Number");
  await until(page, ready);
  for (let last = 0, i = 0; i < 4; i++) {
    await scroll(page, height);
    await until(page, `${height} > ${last}`);
    last = await ask(page, height);
    assert.equal(await ask(page, empty), 0);
  }
}, many);

inBrowser("the line that changes the width is next to the scroll bar, and not over it", "/mailbox/100", wide, async (page) => {
  await until(page, ready);
  const [bar, line] = await ask(page, `[${box}.getBoundingClientRect().right, document.querySelector("[role=separator][tabindex]").getBoundingClientRect().left]`);
  assert.ok(line >= bar - 1.01, `${line} and ${bar}`);
});
});
