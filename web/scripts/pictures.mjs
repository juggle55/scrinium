// Writes the icons and pictures of the README into docs/images, from the made-up data. Run it
// again when Scrinium looks different: make pictures

import { mkdirSync, writeFileSync } from "node:fs";
import { Chrome, findChrome } from "./chrome.mjs";
import { files } from "./icons.mjs";
import { serve } from "./screens.mjs";

const images = new URL("../../docs/images/", import.meta.url);
mkdirSync(new URL("icons/", images), { recursive: true });
for (const [name, svg] of Object.entries(files)) {
  writeFileSync(new URL(`icons/${name}`, images), svg);
}

const path = findChrome();
if (!path) {
  console.error("The icons are written, but the pictures need Chrome or Chromium. The variable CHROME can say where it is.");
  process.exit(1);
}
const wide = { width: 1440, height: 810 };
/** What there is besides the usual: tasks, icons for the accounts, and mail that others share. All accounts are closed, so that each of them shows. */
const usual = { language: "en", tasks: true, icons: ["home", "work", "people"], sharedMail: true, sharedIcon: "music" };
const before = "localStorage.setItem('scrinium.openAccounts', '[]');";
const pictures = {
  mail: { path: "/", size: wide, first: "document.querySelector('[data-list] li[data-message] button').click()", shows: "document.querySelector('main h1, main h2')?.innerText.includes('Grandma') && document.body.innerText.includes('11 unread')" },
  calendar: { path: "/calendar", size: wide, options: { ...usual, sharedMail: false, allInOne: true, sharedCalendars: true }, shows: "document.body.innerText.includes('Team meeting')" },
  phone: { path: "/", size: { width: 390, height: 844 }, shows: "document.querySelector('li[data-message]')" },
};

const [chrome, server] = await Promise.all([Chrome.start(path), serve()]);
let all = 0;
for (const [name, { path, size, options = usual, first, shows }] of Object.entries(pictures)) {
  for (const mode of ["light", "dark"]) {
    // Two pixels for each one of the page, for sharp screens.
    const { page, api } = await server.open(chrome, path, { ...size, scale: 2, dark: mode === "dark", language: "en-GB", before }, options);
    if (first) {
      await page.until("document.querySelector('[data-list] li[data-message] button')");
      await page.run(first);
    }
    await page.until(shows);
    for (let asked = -1; asked !== api.asked.length; ) { // until it asks for nothing more
      asked = api.asked.length;
      await new Promise((resolve) => setTimeout(resolve, 400));
    }
    if (page.complaints().length > 0) {
      throw new Error(`${name}: ${page.complaints()}`);
    }
    const png = await page.picture();
    writeFileSync(new URL(`${name}-${mode}.png`, images), png);
    console.log(`${name}-${mode}.png  ${Math.round(png.length / 1000)} kB`);
    all += png.length;
    await page.close();
  }
}
await Promise.all([chrome.close(), server.close()]);
console.log(`together ${(all / 1e6).toFixed(1)} MB. More than 2 MB would make the README slow.`);
