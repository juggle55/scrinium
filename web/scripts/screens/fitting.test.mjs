// Mail that is wider than a phone, in a real browser with a made-up API. See browser.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, inBrowser, phone, until, wide } from "../browser.mjs";

const image = "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='4' height='1'%3E%3Crect width='4' height='1' fill='red'/%3E%3C/svg%3E";
const text = "Most newsletters are made for a column of 600 pixels, and on a phone half of each line used to be out of sight.";
const newsletter = `<table width="100%"><tr><td align="center"><table width="600" cellspacing="0" style="width:600px"><tr><td width="600" style="padding:20px;font-size:14px"><h1>Sale</h1><img width="560" height="140" src="${image}"><p id="text">${text}</p></td></tr></table></td></tr></table>`;
const mails = {
  "a newsletter": newsletter,
  "two columns": `<table width="640"><tr><td width="320" style="font-size:14px"><img width="300" height="75" src="${image}"><p id="text">${text}</p></td><td width="320">${text}</td></tr></table>`,
  "boxes": `<div style="width:700px;min-width:700px;padding:20px;font-size:14px"><div style="width:640px" id="text">${text}</div></div>`,
};
/** A table with numbers, which cannot wrap. */
const numbers = `<table id="text" style="white-space:nowrap;font-size:14px"><tr>${"<td>1,234.56</td>".repeat(12)}</tr></table>`;

const frame = "document.querySelector('[data-open] iframe')";
const inner = `${frame}?.contentDocument`;
const ready = `${inner}?.body?.innerText && ${inner}.readyState === "complete" && ${frame}.clientHeight !== 160`;
/** What is out of sight sideways, how much smaller all of it is, and the size of the text. */
const look = `(() => {
  const page = ${inner}, root = page.documentElement;
  return { out: root.scrollWidth - root.clientWidth, zoom: page.body.style.zoom || "1", size: getComputedStyle(page.getElementById("text")).fontSize };
})()`;
const toggle = "button('Originalgröße')";
const at = "/mailbox/100/m/1002";

describe("mail that is too wide", { concurrency: 4 }, () => {
for (const [what, html] of Object.entries(mails)) {
  for (const conversations of [true, false]) {
    inBrowser(`${what} wraps, and its text stays as large${conversations ? "" : ", also without conversations"}`, at, phone, async (page) => {
      await until(page, `${ready} && ${toggle}`);
      const { out, zoom, size } = await ask(page, look);
      assert.deepEqual([out, size], [0, "14px"]);
      assert.ok(Number(zoom) > 0.9, zoom);
      // Images keep their shape, and nothing touches the edge.
      const shape = await ask(page, `[...${inner}.images].map((i) => i.getBoundingClientRect()).every((r) => Math.abs(r.width / r.height - 4) < 0.1)`);
      assert.equal(shape, true);
      assert.ok(await ask(page, `${inner}.body.scrollWidth <= ${inner}.body.clientWidth + 1`));
      assert.equal(await ask(page, "document.documentElement.scrollWidth <= innerWidth"), true);
    }, { html, conversations });
  }
}

inBrowser("what cannot wrap gets smaller, and back", at, phone, async (page) => {
  await until(page, `${ready} && ${toggle}`);
  const fitted = await ask(page, look);
  assert.equal(fitted.out, 0);
  assert.ok(Number(fitted.zoom) < 0.8 && Number(fitted.zoom) >= 0.4, fitted.zoom);
  const height = await ask(page, `${frame}.clientHeight`);
  await click(page, "Originalgröße");
  await until(page, `button("An den Bildschirm anpassen") && ${inner}.documentElement.scrollWidth > innerWidth && !${inner}.body.style.zoom && ${frame}.clientHeight > ${height}`);
  await click(page, "An den Bildschirm anpassen");
  await until(page, `${toggle} && ${inner}.documentElement.scrollWidth === ${inner}.documentElement.clientWidth`);
}, { html: numbers });

inBrowser("a phone that is turned begins anew", at, phone, async (page) => {
  await until(page, `${ready} && ${toggle}`);
  await page.resize({ width: 700, height: 390 });
  await until(page, `${inner}.querySelector("img").getBoundingClientRect().width === 560`);
  await page.resize(phone);
  await until(page, `${inner}.documentElement.scrollWidth === ${inner}.documentElement.clientWidth && ${inner}.querySelector("img").getBoundingClientRect().width < 350`);
}, { html: newsletter });

inBrowser("a message that fits is left as it is", at, phone, async (page) => {
  await until(page, ready);
  assert.equal(await ask(page, `!!${toggle} || !!${inner}.body.getAttribute("style")`), false);
}, { html: `<p id="text">${text}</p><table><tr><td width="90">a</td><td>b</td></tr></table>` });

inBrowser("a message that is loaded before React is done gets its height", "/", wide, async (page) => {
  // The frame alone. If drawing takes React longer than some milliseconds, as on a busy computer, it lets others go first before it does
  // what comes after drawing. Here, that is until the frame is loaded. Measuring comes late, too.
  await ask(page, `(async () => {
    const main = await (await fetch("/src/main.tsx")).text();
    const from = (name) => import(new RegExp('from "([^"]*/' + name + '[.]js[^"]*)"').exec(main)[1]).then((m) => m.default ?? m);
    const [React, { createRoot }, { default: MessageFrame }] = await Promise.all([from("react"), from("react-dom_client"), import("/src/MessageFrame.tsx")]);
    const place = document.body.appendChild(Object.assign(document.createElement("div"), { id: "alone" }));
    const post = MessagePort.prototype.postMessage;
    let held = [];
    MessagePort.prototype.postMessage = function (...a) {
      const go = () => post.apply(this, a);
      held && place.querySelector("iframe") ? held.push(go) : go();
    };
    document.addEventListener("load", ({ target }) => place.contains(target) && (held.forEach((go) => go()), (held = undefined)), true);
    window.ResizeObserver = class extends ResizeObserver {
      constructor(measured) { super((...a) => setTimeout(() => this.ended || measured(...a), 200)); }
      disconnect() { this.ended = true; super.disconnect(); }
    };
    const slow = () => { for (const end = performance.now() + 30; performance.now() < end; ); };
    createRoot(place).render(React.createElement(React.StrictMode, null,
      React.createElement(MessageFrame, { whole: true, srcDoc: "<p style='height:500px'>Hello</p>" }), React.createElement("i", { ref: slow })));
  })()`);
  await until(page, "document.querySelector('#alone iframe')?.clientHeight > 490");
});

inBrowser("on a computer, nothing changes", at, wide, async (page) => {
  await until(page, ready);
  assert.equal(await ask(page, `!!${toggle} || !!${inner}.querySelector("table table").style.maxWidth || ${inner}.querySelector("img").width !== 560`), false);
}, { html: newsletter });
});
