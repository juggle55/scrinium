// Builds the demo and looks at it in Chrome, from files alone. The made-up API changes with the tests, and nobody else would notice that
// it does not work in the page any more.

import assert from "node:assert/strict";
import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { extname, join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import { build } from "vite";
import { Chrome, findChrome } from "./chrome.mjs";

const path = findChrome();
const skip = path || process.env.SCRINIUM_TEST_BROWSER ? false : "there is no Chrome or Chromium";
const types = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".json": "application/json", ".svg": "image/svg+xml", ".png": "image/png", ".woff2": "font/woff2", ".txt": "text/plain" };

/** A host of static pages: what is no file is the page. */
function host(folder, asked) {
  return new Promise((resolve) => {
    const server = createServer(({ url }, res) => {
      const { pathname } = new URL(url, "http://localhost");
      asked.push(pathname);
      const name = pathname === "/" || !extname(pathname) ? "/index.html" : pathname;
      try {
        const content = readFileSync(join(folder, name));
        res.writeHead(200, { "Content-Type": types[extname(name)] ?? "application/octet-stream" }).end(content);
      } catch {
        res.writeHead(404).end();
      }
    }).listen(0, "127.0.0.1", () => resolve(server));
  });
}

test("the demo works without a server", { skip, timeout: 120_000 }, async (t) => {
  const folder = mkdtempSync(join(tmpdir(), "scrinium-demo-"));
  t.after(() => rmSync(folder, { recursive: true, force: true }));
  const root = fileURLToPath(new URL("..", import.meta.url));
  await build({ root, configFile: join(root, "vite.demo.config.ts"), logLevel: "error", build: { outDir: folder, emptyOutDir: true } });
  const asked = [];
  const [server, chrome] = await Promise.all([host(folder, asked), Chrome.start(path)]);
  t.after(async () => {
    server.close();
    server.closeAllConnections();
    await chrome.close();
  });
  const at = `http://127.0.0.1:${server.address().port}`;
  const welcome = "document.querySelector('[data-demo]')";
  const says = (text) => `document.body.innerText.includes(${JSON.stringify(text)})`;
  for (const [language, title] of [["de-DE", "Das ist eine Demo von Scrinium"], ["en-US", "This is a demo of Scrinium"]]) {
    const page = await chrome.open({ width: 1280, language });
    await page.goto(at);
    await page.until(`${welcome}?.open && ${welcome}.innerText.includes(${JSON.stringify(title)})`);
    // In the colours of the app, so that its styles are there.
    assert.notEqual(await page.run(`getComputedStyle(${welcome}.querySelector("button")).backgroundColor`), "rgba(0, 0, 0, 0)");
    await page.press("Enter"); // the button has the focus
    await page.until(`!${welcome} && document.querySelectorAll("[data-list] li[data-message]").length > 3`);
    await page.run(`document.querySelector("[data-list] li[data-message] button").click()`);
    await page.until(says("Grandma is really looking forward to tonight"));
    for (const [address, text] of [["/calendar/week/2026-12-24", "Lunch"], ["/contacts", "Anna Bennett"], ["/tasks/today", "Candles"], ["/settings/about", readFileSync(join(root, "../CHANGELOG.md"), "utf8").match(/^## v(\S+)/m)[1]]]) {
      await page.goto(at + address);
      await page.until(`${welcome} && ${says(text)}`);
    }
    assert.deepEqual(page.complaints(), []);
    await page.close();
  }
  assert.deepEqual(asked.filter((a) => a.startsWith("/api") || a.startsWith("/locales")), [], "everything is answered in the page");
});
