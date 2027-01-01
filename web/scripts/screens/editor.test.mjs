// Writing formatted text with keys and with an input method, in a real browser with a made-up API. How the text changes is
// tested in richText.test.ts. This is about what each browser does by itself, which differs. See browser.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, happens, inBrowser, press, until, wide } from "../browser.mjs";
import { closeForm, never } from "../writing.mjs";

const editor = "document.querySelector('[data-editor]')";
/** The lines with their kind and depth, and what is bold in stars: "text: some *bold* word". */
const lines = `[...${editor}.children].map((l) => {
  const { kind, quote, level } = l.dataset;
  const text = [...l.childNodes].map((n) => (n.nodeName === "STRONG" ? "*" + n.textContent + "*" : n.nodeName === "BR" ? "" : n.textContent)).join("");
  return kind + (+level ? "+" + level : "") + (+quote ? ">" : "") + ": " + text;
})`;
const shows = (page, ...want) => until(page, `JSON.stringify(${lines}) === ${JSON.stringify(JSON.stringify(want))}`);
/** Key by key, as with a keyboard. */
const keys = async (page, ...all) => {
  for (const one of all) {
    for (const key of one.length > 1 && /^(Enter|Tab|Home|End|Delete|Backspace|Arrow\w+)$/.test(one) ? [one] : one) {
      await page.press(key);
    }
  }
};
/** Selects from a place in a line to one in another. */
const select = (page, line, from, to, end) =>
  ask(page, `(() => {
    const at = (l, n) => { const w = document.createTreeWalker(${editor}.children[l], NodeFilter.SHOW_TEXT); for (let t; (t = w.nextNode()); n -= t.length) if (n <= t.length) return [t, n]; return [${editor}.children[l], 0]; };
    getSelection().setBaseAndExtent(...at(${line}, ${from}), ...at(${to}, ${end}));
  })()`);
/** A new message with the caret in its text. */
const begin = async (page) => {
  await until(page, "button('Neue Nachricht')");
  await click(page, "Neue Nachricht");
  await until(page, editor);
  await ask(page, `${editor}.focus()`);
  await until(page, `document.activeElement === ${editor}`);
};
/** What the server gets is what the page shows. */
const stored = async (page, api, want) => {
  await closeForm(page);
  await until(page, "!document.querySelector('[data-compose]')");
  assert.deepEqual(api.drafts[0].rich.map((b) => `${b.kind}: ${b.spans.map((s) => (s.bold ? `*${s.text}*` : s.text)).join("")}`), want);
};
const write = (name, run) => inBrowser(name, "/", { ...wide, ...never }, async (page, api) => {
  await begin(page);
  await run(page, api);
}, { formatting: true });

describe("the editor", { concurrency: 4 }, () => {
write("key by key, with something bold in the middle", async (page, api) => {
  await keys(page, "one ");
  await page.press("b", { ctrl: true });
  await keys(page, "two");
  await page.press("b", { ctrl: true });
  await keys(page, " three", "Enter", "four");
  await shows(page, "text: one *two* three", "text: four");
  await stored(page, api, ["text: one *two* three", "text: four"]);
});

write("in the middle of a line, and at its ends", async (page) => {
  await keys(page, "bcd", "Home", "a", "End", "e", "ArrowLeft", "ArrowLeft", "x");
  await shows(page, "text: abcxde");
  await keys(page, "Backspace", "Delete");
  await shows(page, "text: abce");
});

write("deleting joins lines, and typing takes the place of several", async (page) => {
  await keys(page, "one", "Enter", "two", "Enter", "three", "Home", "Backspace");
  await shows(page, "text: one", "text: twothree");
  await select(page, 0, 3, 0, 3);
  await keys(page, "Delete");
  await shows(page, "text: onetwothree");
  await select(page, 0, 3, 0, 3);
  await keys(page, "Enter");
  await shows(page, "text: one", "text: twothree");
  await select(page, 0, 1, 1, 3);
  await keys(page, "X", "Y");
  await shows(page, "text: oXYthree");
});

write("Shift and Enter begins a line in the same paragraph", async (page, api) => {
  await keys(page, "one");
  await page.press("Enter", { shift: true });
  await keys(page, "two", "Enter", "three");
  await until(page, `${editor}.children.length === 2 && ${editor}.innerText.startsWith("one\\ntwo")`);
  await closeForm(page);
  await happens(() => api.drafts.some((d) => JSON.stringify(d.rich?.map((b) => b.spans.map((s) => s.text).join(""))) === JSON.stringify(["one\ntwo", "three"])));
});

write("taking back, and doing it again", async (page) => {
  await keys(page, "one", "Enter", "two", "Enter"); // what is typed without a pause is one step, and Enter ends it
  await select(page, 0, 0, 1, 3);
  await keys(page, "Backspace");
  await shows(page, "text: ", "text: ");
  await page.press("z", { ctrl: true });
  await shows(page, "text: one", "text: two", "text: ");
  await page.press("y", { ctrl: true });
  await shows(page, "text: ", "text: ");
  await page.press("z", { ctrl: true });
  await shows(page, "text: one", "text: two", "text: ");
  await keys(page, "ArrowRight", "x"); // to the end of what is selected
  await until(page, `${lines}.join() === "text: one,text: twox,text: "`);
});

write("whole lines go, and nothing of those around them", async (page) => {
  await keys(page, "one", "Enter", "two", "Enter", "three", "Enter", "four");
  await select(page, 1, 0, 2, 5);
  await keys(page, "Backspace");
  await shows(page, "text: one", "text: ", "text: four");
  await select(page, 2, 0, 2, 4);
  await keys(page, "Delete");
  await shows(page, "text: one", "text: ", "text: ");
  await select(page, 0, 0, 0, 3);
  await keys(page, "Backspace");
  await shows(page, "text: ", "text: ", "text: ");
});

write("a list: the next item, a deeper one, and out of it", async (page, api) => {
  await press(page, "button('Liste')");
  await until(page, "button('Liste').ariaPressed === 'true'");
  await keys(page, "one", "Enter", "Tab", "two");
  await shows(page, "bullet: one", "bullet+1: two");
  await keys(page, "Enter", "Enter", "three", "Enter", "Enter", "four");
  await shows(page, "bullet: one", "bullet+1: two", "bullet: three", "text: four");
  await stored(page, api, ["bullet: one", "bullet: two", "bullet: three", "text: four"]);
});

write("a quotation, and writing below it", async (page) => {
  await keys(page, "said");
  await press(page, "button('Zitat')");
  await shows(page, "text>: said");
  await keys(page, "End", "Enter", "Enter", "mine");
  await shows(page, "text>: said", "text: mine");
});

write("an input method: at the end, in the middle, twice, and in a list", async (page, api) => {
  await keys(page, "ab");
  await page.compose("に", "にほ", "日本");
  await shows(page, "text: ab日本");
  await select(page, 0, 1, 0, 1);
  await page.compose("M", "Mo");
  await page.compose("n", "no");
  await shows(page, "text: aMonob日本");
  await keys(page, "End", "Enter");
  await press(page, "button('Liste')");
  await page.compose("o", "one");
  await keys(page, "Enter");
  await page.compose("t", "two");
  await shows(page, "text: aMonob日本", "bullet: one", "bullet: two");
  await stored(page, api, ["text: aMonob日本", "bullet: one", "bullet: two"]);
});

write("an input method in the place of what is selected, and taking it back", async (page) => {
  await keys(page, "one", "Enter", "two", "Enter", "three", "Enter"); // the last one ends the step
  await select(page, 0, 0, 0, 3);
  await page.compose("e", "eins");
  await shows(page, "text: eins", "text: two", "text: three", "text: ");
  await select(page, 0, 2, 1, 1);
  await page.compose("X");
  await shows(page, "text: eiXwo", "text: three", "text: ");
  await page.press("z", { ctrl: true }); // together with the first one, if there was no pause
  await until(page, `/^text: (one|eins),text: two,text: three,text: $/.test(${lines}.join())`);
});

write("an input method next to something bold keeps both", async (page) => {
  await keys(page, "one two");
  await select(page, 0, 0, 0, 3);
  await page.press("b", { ctrl: true });
  await shows(page, "text: *one* two");
  await select(page, 0, 7, 0, 7);
  await page.compose("t", "th", "three");
  await shows(page, "text: *one* twothree");
});
});
