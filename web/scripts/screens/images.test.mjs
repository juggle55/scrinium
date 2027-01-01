// Images in the text of a message, in a real browser with a made-up API. See browser.mjs.

import assert from "node:assert/strict";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { after, describe } from "node:test";
import { ask, click, happens, inBrowser, phone, until, wide } from "../browser.mjs";
import { engine, Unable } from "../otherBrowsers.mjs";
import { field, never, stored } from "../writing.mjs";

const editor = "document.querySelector('[data-editor]')";
const bar = "document.querySelector('[data-image-bar]')";
const alt = `${bar}?.querySelector("input")`;
/** The lines: text, or [description size] for an image. * is the chosen one. */
const lines = `[...${editor}.children].map((l) => l.dataset.kind === "image" ? "[" + l.querySelector("img").alt + " " + l.dataset.size + "]" + (l.hasAttribute("data-chosen") ? "*" : "") : l.innerText.replace(/\\n$/, ""))`;
const shows = (page, ...want) => until(page, `JSON.stringify(${lines}) === ${JSON.stringify(JSON.stringify(want))}`);
const loaded = `[...${editor}.querySelectorAll("img")].every((i) => i.complete && i.naturalWidth > 0)`;

/** Makes a picture in the page. A photo has EXIF data: it lies on its side, and says where it was taken. */
const make = `window.make = async (name, type, width, height, { photo = false, holes = false } = {}) => {
  const canvas = document.createElement("canvas");
  Object.assign(canvas, { width, height });
  const c = canvas.getContext("2d");
  if (!holes) { c.fillStyle = "#c33"; c.fillRect(0, 0, width, height); }
  c.fillStyle = "#36c"; c.fillRect(0, 0, width / 2, height / 2);
  let data = new Uint8Array(await (await new Promise((r) => canvas.toBlob(r, type))).arrayBuffer());
  if (photo) {
    const tiff = [0x4d, 0x4d, 0, 42, 0, 0, 0, 8, 0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, 6, 0, 0, 0, 0, 0, 0];
    const exif = [...new TextEncoder().encode("Exif\\0\\0"), ...tiff, ...new TextEncoder().encode("GPS 38.7223 -9.1393")];
    const size = exif.length + 2;
    data = new Uint8Array([...data.slice(0, 2), 0xff, 0xe1, size >> 8, size & 255, ...exif, ...data.slice(2)]);
  }
  return new File([data], name, { type });
};
// Whether the browser makes any. After its process for graphics has failed, it takes a moment.
window.makes = async () => {
  for (let i = 0; i < 6; i++) {
    const canvas = Object.assign(document.createElement("canvas"), { width: 8, height: 8 });
    canvas.getContext("2d").fillRect(0, 0, 8, 8);
    if (await new Promise((r) => canvas.toBlob(r, "image/png"))) return true;
    await new Promise((r) => setTimeout(r, 500));
  }
  return false;
};
window.pick = (files) => { const d = new DataTransfer(); files.forEach((f) => d.items.add(f)); const i = document.querySelector("[data-image-picker]"); i.files = d.files; i.dispatchEvent(new Event("change", { bubbles: true })); };
window.pasteFiles = (target, files, texts = {}) => { const d = new DataTransfer(); files.forEach((f) => d.items.add(f)); for (const [k, v] of Object.entries(texts)) d.setData(k, v); clip("paste", target, d); };
// Firefox makes a ClipboardEvent only with data of its own.
window.clip = (type, target, clipboardData) => { target.dispatchEvent(Object.defineProperty(new Event(type, { bubbles: true, cancelable: true }), "clipboardData", { value: clipboardData })); };
1`;
const pick = (page, ...files) => page.run(`Promise.all([${files.join(", ")}].map((f) => make(...f))).then(pick)`);
const cat = '["cat.png", "image/png", 300, 200]';
const dog = '["dog.png", "image/png", 200, 100]';

/** The form with formatted text, and the caret in it. */
const write = async (page, text = "") => {
  await until(page, "button('Neue Nachricht')");
  await click(page, "Neue Nachricht");
  await until(page, editor);
  await page.run(make);
  if (engine === "safari" && !(await page.run("makes()"))) {
    throw new Unable("on this Mac, it makes no pictures at all"); // one of those of GitHub, now and then
  }
  await page.run(`${editor}.focus()`);
  if (text) {
    await page.type(text);
  }
};
const images = (api, at = 0) => api.drafts[at].rich.filter((b) => b.image).map((b) => b.image);
const formatted = { formatting: true };
const none = { ...wide, ...never };

const dir = mkdtempSync(join(tmpdir(), "scrinium-images-"));
after(() => rmSync(dir, { recursive: true, force: true }));
const file = join(dir, "small.png");
writeFileSync(file, Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==", "base64"));

describe("images in the text", { concurrency: 4 }, () => {
inBrowser("a photo becomes smaller, stands upright, and does not say where it was taken", "/mailbox/100", none, async (page, api) => {
  await write(page, "Look");
  await pick(page, '["IMG_4711.jpg", "image/jpeg", 2400, 1200, { photo: true }]');
  await shows(page, "Look", "[ medium]*", "");
  await until(page, loaded);
  assert.deepEqual(await ask(page, `(() => { const i = ${editor}.querySelector("img"); return [i.naturalWidth, i.naturalHeight]; })()`), [800, 1600]);
  const [{ type, data }] = api.pictures.values();
  assert.equal(type, "image/jpeg");
  // A Mac writes an "Exif" of its own, with the size. Nothing of the photo may be in it.
  assert.equal([...(process.platform === "darwin" ? [] : ["Exif"]), "GPS", "4711"].some((x) => Buffer.from(data).includes(x)), false);
  // The description is asked for at once.
  await until(page, `document.activeElement === ${alt}`);
  await page.type("A cat");
  await until(page, `${editor}.querySelector("img").alt === "A cat"`);
  await page.press("Enter");
  await until(page, `document.activeElement === ${editor}`);
  await page.type("More");
  await shows(page, "Look", "[A cat medium]", "More");
  await click(page, "Schließen");
  await until(page, "!document.querySelector('[data-compose]')");
  assert.deepEqual(images(api).map((i) => [i.alt, i.size]), [["A cat", "medium"]]);
}, formatted);

inBrowser("an input method writes below a chosen image, and never in its place", "/mailbox/100", none, async (page) => {
  await write(page, "Look");
  await pick(page, cat);
  await shows(page, "Look", "[ medium]*", "");
  await until(page, `document.activeElement === ${alt}`);
  await page.press("Enter");
  await until(page, `document.activeElement === ${editor}`);
  await page.compose("M", "Mo", "More");
  await shows(page, "Look", "[ medium]", "More");
  // Also if there is no empty line below it.
  await page.press("Home");
  await page.press("ArrowUp");
  await shows(page, "Look", "[ medium]*", "More");
  await page.compose("O", "Or");
  await shows(page, "Look", "[ medium]", "Or", "More");
}, formatted);

inBrowser("transparent pictures and drawings stay PNG, and WebP becomes something older", "/mailbox/100", none, async (page, api) => {
  await write(page);
  await pick(page, '["a.png", "image/png", 40, 40, { holes: true }]', '["b.webp", "image/webp", 40, 40]', '["c.webp", "image/webp", 40, 40, { holes: true }]');
  await until(page, `${editor}.querySelectorAll("img").length === 3 && ${loaded}`);
  assert.equal(await ask(page, `document.activeElement === ${alt}`), false); // several are not asked about
  const types = [...api.pictures.values()].map((p) => p.type);
  assert.ok(types[0] === "image/png" && types[2] === "image/png" && ["image/png", "image/jpeg"].includes(types[1]), String(types));
}, formatted);

inBrowser("with the keyboard: choosing, describing, writing around, removing and undo", "/mailbox/100", none, async (page) => {
  await write(page, "ab");
  await pick(page, cat);
  await shows(page, "ab", "[ medium]*", "");
  await page.press("Escape"); // from the description back into the text
  await until(page, `document.activeElement === ${editor}`);
  await page.press("ArrowDown");
  await shows(page, "ab", "[ medium]", "");
  await page.type("cd");
  await page.press("Home");
  await page.press("ArrowLeft");
  await shows(page, "ab", "[ medium]*", "cd");
  await page.press("ArrowLeft");
  await page.type("x");
  await shows(page, "abx", "[ medium]", "cd");
  await page.press("ArrowDown");
  await shows(page, "abx", "[ medium]*", "cd");
  await until(page, `document.querySelector("[role=status].sr-only")?.innerText !== undefined && [...document.querySelectorAll("[role=status]")].some((s) => s.textContent.includes("Bild: ohne Beschreibung"))`);
  await page.press("k", { ctrl: true });
  await until(page, `document.activeElement === ${alt}`);
  await page.type("Cat");
  await page.press("Enter");
  await page.press("Enter");
  await shows(page, "abx", "[Cat medium]", "", "cd");
  await page.press("Backspace"); // the empty line goes, and the image is chosen
  await shows(page, "abx", "[Cat medium]*", "cd");
  await page.press("Enter", { shift: true });
  await shows(page, "abx", "", "[Cat medium]", "cd");
  await page.press("ArrowDown");
  await page.press("Delete");
  await shows(page, "abx", "", "cd");
  await page.press("z", { ctrl: true });
  await shows(page, "abx", "", "[Cat medium]*", "cd");
  await page.press("ArrowUp");
  await page.press("ArrowUp");
  await page.press("End");
  await page.press("Delete"); // forwards, over the empty line
  await page.press("Delete"); // and the image behind it
  await shows(page, "abx", "cd");
  await page.press("z", { ctrl: true });
  await shows(page, "abx", "[Cat medium]", "cd");
  await page.press("a", { ctrl: true });
  await page.press("Backspace");
  await shows(page, "");
}, formatted);

inBrowser("with the mouse: choosing, another size, the original instead", "/mailbox/100", none, async (page, api) => {
  await write(page, "ab");
  await pick(page, cat, dog);
  await until(page, `${editor}.querySelectorAll("img").length === 2 && ${loaded}`);
  const middle = await ask(page, `(() => { const r = ${editor}.querySelector("img").getBoundingClientRect(); return [r.x + r.width / 2, r.y + r.height / 2]; })()`);
  await page.clickAt(...middle);
  await shows(page, "ab", "[ medium]*", "[ medium]", "");
  await ask(page, `(() => { const s = ${bar}.querySelector("select"); s.value = "small"; s.dispatchEvent(new Event("change", { bubbles: true })); })()`);
  await shows(page, "ab", "[ small]*", "[ medium]", "");
  await click(page, "Original anhängen");
  await shows(page, "ab", "[ medium]", "");
  await until(page, "document.querySelector('[aria-label=\"Anhänge\"]')?.innerText.includes('cat.png')");
  await happens(() => api.drafts[0].attachments.length > 0);
  assert.deepEqual(api.drafts[0].attachments.map((a) => a.name), ["cat.png"]);
}, formatted);

inBrowser("pasting: a picture alone goes into the text, but not that of a text", "/mailbox/100", none, async (page) => {
  await write(page, "ab");
  await page.run(`make(...${cat}).then((f) => pasteFiles(${editor}, [f], { "text/html": '<img src="https://x.test/a.png">' }))`);
  await shows(page, "ab", "[ medium]*", "");
  await page.press("Escape");
  await page.press("ArrowDown");
  await page.run(`make(...${cat}).then((f) => pasteFiles(${editor}, [f], { "text/plain": "a table" }))`);
  await shows(page, "ab", "[ medium]", "a table");
  // Copied and pasted within the text, it is the same one.
  await page.press("a", { ctrl: true });
  await page.run(`(() => { const d = new DataTransfer(); clip("copy", ${editor}, d); window.copied = d; })()`);
  assert.equal(await page.run("copied.getData('text/html').includes('<img')"), false);
  await page.press("ArrowRight");
  await page.press("Enter");
  await page.run(`clip("paste", ${editor}, copied)`);
  await shows(page, "ab", "[ medium]", "a table", "ab", "[ medium]", "a table");
}, formatted);

inBrowser("dropping onto the text shows where, and next to it attaches", "/mailbox/100", none, async (page, api) => {
  await write(page, "ab");
  await page.press("Enter");
  await page.type("cd");
  const [x, y] = await ask(page, `(() => { const r = ${editor}.children[1].getBoundingClientRect(); return [r.x + 40, r.y + 2]; })()`);
  await page.dragFiles([file], x, y, "over");
  await until(page, "document.querySelector('[data-gap]') && !document.querySelector('[data-drop]')");
  await page.dragFiles([file], x, y, "drop");
  await shows(page, "ab", "[ medium]*", "cd");
  assert.equal(await ask(page, "!!document.querySelector('[data-gap], [data-drop]')"), false);
  const beside = await ask(page, "(() => { const r = document.querySelector('[data-compose] input[aria-label=Betreff]').getBoundingClientRect(); return [r.x + 10, r.y + 10]; })()");
  await page.dragFiles([file], ...beside, "over");
  await until(page, "document.querySelector('[data-drop]')");
  await page.dragFiles([file], ...beside, "drop");
  await until(page, "document.querySelector('[aria-label=\"Anhänge\"]')?.innerText.includes('small.png')");
  await happens(() => api.drafts[0].attachments.length === 1);
}, formatted);

inBrowser("what is no image says so, and turning formatting off keeps the images as files", "/mailbox/100", none, async (page, api) => {
  await write(page, "ab");
  await page.run(`pick([new File(["<svg/>"], "logo.svg", { type: "image/svg+xml" }), new File(["x"], "broken.png", { type: "image/png" })])`);
  await until(page, "document.querySelector('[data-compose]').innerText.includes('broken.png: Diese Datei ist kein Bild')");
  assert.equal(api.pictures.size, 0);
  await pick(page, cat);
  await until(page, `${editor}.querySelector("img")`);
  await click(page, "Formatierung");
  await until(page, "document.querySelector('dialog[open]')?.innerText.includes('Die Bilder werden zu Anhängen.')");
  await ask(page, "[...document.querySelectorAll('dialog[open] button')].find((b) => b.innerText === 'Formatierung entfernen').click()");
  await until(page, `${field} && document.querySelector('[aria-label="Anhänge"]')?.innerText.includes("image.")`);
  // In a plain message, a picture is a file.
  await page.run(`make(...${dog}).then((f) => pasteFiles(${field}, [f]))`);
  await until(page, "document.querySelector('[aria-label=\"Anhänge\"]').innerText.includes('dog.png')");
}, formatted);

inBrowser("on phones, the bar for an image is above the keyboard", "/mailbox/100", { ...phone, ...never }, async (page) => {
  await until(page, "button('Schreiben')");
  await click(page, "Schreiben");
  await until(page, editor);
  await page.run(make);
  await pick(page, cat);
  await until(page, `document.activeElement === ${alt}`);
  assert.equal(await ask(page, `${bar}.getBoundingClientRect().right <= innerWidth && ${bar}.closest("[data-tools]") !== null`), true);
}, formatted);
});
