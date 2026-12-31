// The pages of the mail in a real browser, with a made-up API. Skipped if there is no
// Chrome or Chromium, unless SCRINIUM_TEST_BROWSER is set.

import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { describe, test } from "node:test";
import { ask, click, drawer, happens, inBrowser, phone, press, quiet, tooSmall, until, wide } from "./browser.mjs";
// In the same process, so that there is one browser and one server for all pages.
import "./screens/accounts.test.mjs";
import "./screens/calendar.test.mjs";
import "./screens/columns.test.mjs";
import "./screens/compose.test.mjs";
import "./screens/contacts.test.mjs";
import "./screens/divider.test.mjs";
import "./screens/dragging.test.mjs";
import "./screens/duplicates.test.mjs";
import "./screens/editor.test.mjs";
import "./screens/encryption.test.mjs";
import "./screens/feeds.test.mjs";
import "./screens/fitting.test.mjs";
import "./screens/folders.test.mjs";
import "./screens/front.test.mjs";
import "./screens/groups.test.mjs";
import "./screens/guided.test.mjs";
import "./screens/icons.test.mjs";
import "./screens/images.test.mjs";
import "./screens/invite.test.mjs";
import "./screens/later.test.mjs";
import "./screens/menu.test.mjs";
import "./screens/newsletters.test.mjs";
import "./screens/pages.test.mjs";
import "./screens/rules.test.mjs";
import "./screens/settings.test.mjs";
import "./screens/setup.test.mjs";
import "./screens/sharedcalendar.test.mjs";
import "./screens/sharedmail.test.mjs";
import "./screens/shares.test.mjs";
import "./screens/swiping.test.mjs";
import "./screens/tags.test.mjs";
import "./screens/tasks.test.mjs";
import "./screens/templates.test.mjs";
import "./screens/twosteps.test.mjs";
import "./screens/users.test.mjs";
import "./screens/writing.test.mjs";

// Only this file is run by `npm test`.
test("every file in screens/ is part of this one", () => {
  const own = readFileSync(new URL(import.meta.url), "utf8");
  const forgotten = readdirSync(new URL("screens", import.meta.url)).filter((file) => !own.includes(`import "./screens/${file}";`));
  assert.deepEqual(forgotten, []);
});

const rows = "document.querySelectorAll('[data-list] li[data-message]').length > 0";

describe("the pages of the mail", { concurrency: 4 }, () => {
for (const [width, want] of Object.entries({
  390: { rail: false, folders: false, bottom: true, list: true, main: false, menu: true, write: "Schreiben" },
  768: { rail: true, folders: false, bottom: false, list: true, main: true, menu: true, write: "Neue Nachricht" },
  1024: { rail: true, folders: false, bottom: false, list: true, main: true, menu: true, write: "Neue Nachricht" },
  1280: { rail: true, folders: true, bottom: false, list: true, main: true, menu: false, write: "Neue Nachricht" },
  1440: { rail: true, folders: true, bottom: false, list: true, main: true, menu: false, write: "Neue Nachricht" },
})) {
  const see = `({
    rail: !!rail(), folders: !!folders(), bottom: all("nav").some((n) => n.getAttribute("aria-label") === "Seiten"),
    list: all("[data-list]").length === 1, main: all("main").length === 1, menu: all("[data-menu]").length === 1,
  })`;
  inBrowser(`what shows where at ${width} px`, "/", { width: Number(width), height: 844 }, async (page) => {
    await until(page, rows);
    const { write, ...shown } = want;
    assert.deepEqual(await ask(page, see), shown);
    assert.ok(await ask(page, `!!button(${JSON.stringify(write)})`), write);
    assert.equal(await ask(page, "all('main, [role=main]').length"), 1);
    assert.equal(await ask(page, "heading()"), "Posteingänge");

    // With a message open, a phone shows nothing else.
    await ask(page, "all('[data-list] li[data-message] button')[0].click()");
    await until(page, "document.body.innerText.includes('Hi everyone')");
    const open = width === "390" ? { ...shown, list: false, main: true, bottom: false, menu: false } : shown;
    assert.deepEqual(await ask(page, see), open);
    assert.equal(await ask(page, "heading()"), "Christmas with Grandma: who is bringing what?");
    assert.equal(await ask(page, "document.documentElement.scrollWidth <= innerWidth"), true);
    assert.equal(await ask(page, "all('main, [role=main]').length"), 1);
    // The bar is at the bottom of a phone, in reach of the thumb, and without "junk".
    const [bar, junk] = await ask(page, "[all('[role=toolbar]').at(-1).getBoundingClientRect().top > innerHeight / 2, !!button('In den Spam-Ordner')]");
    assert.deepEqual([bar, junk], width === "390" ? [true, false] : [false, true]);
  });
}

for (const width of [320, 390, 768, 1024, 1200, 1440]) {
  inBrowser(`long names, addresses and subjects do not scroll sideways at ${width} px`, "/", { width, height: 700 }, async (page) => {
    await until(page, rows);
    const fits = async (what) => {
      const out = await ask(page, `[document.documentElement.scrollWidth - innerWidth, ...all("main, [role=main], [data-list], [data-open], header").filter((el) => el.scrollWidth > el.clientWidth + 1).map((el) => el.outerHTML.slice(0, 120))]`);
      assert.deepEqual(out, [0], what);
    };
    await fits("list");
    await ask(page, "all('[data-list] li[data-message] button')[0].click()");
    await until(page, "document.body.innerText.includes('Hi everyone')");
    await click(page, "an Robin");
    await fits("message");
    await ask(page, "history.back()");
    if (width < 1200) {
      await until(page, "all('[data-menu]').length === 1");
      await ask(page, "all('[data-menu]')[0].click()");
      await until(page, drawer);
      assert.equal(await ask(page, `${drawer}.scrollWidth <= ${drawer}.clientWidth + 1`), true, "drawer");
    }
  }, { long: true });
}

inBrowser("only the page that is shown is connected for live updates", "/", wide, async (page, api) => {
  const connected = async () => {
    const end = Date.now() + 10_000;
    while (api.connected() !== 1) {
      assert.ok(Date.now() < end, `${api.connected()} connections`);
      await new Promise((resolve) => setTimeout(resolve, 10));
    }
  };
  await page.until(rows);
  await connected();
  // The browser keeps pages to go back to, and allows six connections to a server without HTTP/2.
  for (const path of ["/all/sent", "/all/archive", "/", "/all/sent", "/all/archive", "/", "/all/sent"]) {
    await page.run(`window.left = true; addEventListener("pageshow", (e) => (window.returned = e.persisted)); setTimeout(() => location.assign(${JSON.stringify(path)})); 1`);
    await page.until(`!window.left && ${rows}`);
    await connected();
  }
  page.keepsPages();
  await page.run("setTimeout(() => history.back()); 1");
  await page.until("window.returned"); // the same page again, not loaded anew
  await connected();
  // Nobody has told it that the session has ended meanwhile.
  await page.run("setTimeout(() => history.forward()); 1");
  await page.until("location.pathname === '/all/sent' && document.readyState === 'complete'");
  await connected();
  api.endSession({ silently: true });
  await page.run("setTimeout(() => history.back()); 1");
  await page.until("document.querySelector('input[type=password]')");
});

/** The rows below an account or a share. */
const inside = (name) => `[...folders().querySelectorAll('[role=group][aria-label="${name}"] span[title]')].map((s) => s.title)`;

inBrowser("an account opens its own folders below it, also after a reload", "/", wide, async (page) => {
  await until(page, rows);
  assert.deepEqual(await ask(page, "[current(rail()), current(folders())]"), ["Mail", "Posteingänge"]);
  // The first account is open at the beginning.
  const personal = ["Posteingang", "Entwürfe", "Gesendet", "Archiv", "Spam", "Papierkorb", "Bills", "2025", "2026", "Travel", "Neuer Ordner"];
  assert.deepEqual(await ask(page, inside("Personal")), personal);
  assert.deepEqual(await ask(page, inside("Work")), []);
  // The name leads to the inbox. As long as the folders do not show, the account is what is chosen.
  await click(page, "Work");
  await until(page, "location.pathname === '/mailbox/200' && current(folders()) === 'Work' && heading() === 'Posteingang'");
  await click(page, "Ordner von Work");
  await click(page, "Ordner von Personal");
  const opened = () => until(page, `current(folders()) === 'Posteingang' && ${inside("Work")}.includes("Archiv") && ${inside("Personal")}.length === 0`);
  await opened();
  await page.reload();
  await opened();
  assert.equal(await ask(page, "current(rail())"), "Mail");

  await click(page, "Ordner von Personal");
  await until(page, `${inside("Personal")}.length > 0`);
  await ask(page, "folders().querySelector('span[title=\"2026\"]').closest('button').click()");
  await until(page, "heading() === 'Bills / 2026' && current(folders()) === '2026'");
  await ask(page, "history.back()");
  await until(page, "location.pathname === '/mailbox/200' && current(folders()) === 'Posteingang'");
  await click(page, "Mail");
  await until(page, "location.pathname === '/' && current(folders()) === 'Posteingänge'");
});

inBrowser("a kind of folder in one account has an address, as before", "/all/archive/2", wide, async (page) => {
  await until(page, "subjects().join() === 'Minutes from November' && heading() === 'Archiv' && current(folders()) === 'Archiv'");
  await click(page, "Markiert");
  await until(page, "subjects().length === 3");
  assert.deepEqual(await ask(page, "subjects()"), ["Christmas with Grandma: who is bringing what?", "Your booking: Lisbon, March 14 to 18", "Heating maintenance"]);
});

inBrowser("paused accounts and kinds that no account has are left out", "/", wide, async (page) => {
  await until(page, rows);
  const kinds = await ask(page, "[...folders().querySelector('section').querySelectorAll('span[title]')].map((s) => s.title)");
  assert.deepEqual(kinds, ["Posteingänge", "Markiert", "Entwürfe", "Gesendet"]);
  assert.deepEqual(await ask(page, "[...folders().querySelectorAll('[role=group]')].map((g) => g.querySelector('button[title]:not([aria-expanded])').innerText.replace(/\\s+/g, ''))"), ["PPersonalpausiert", "WWorkpausiert", "CClub11ungelesen"]);
}, { paused: [1, 2] });

const closing = {
  "choosing a folder": async (page) => {
    await ask(page, `[...${drawer}.querySelectorAll("nav button")].find((b) => b.innerText.trim() === "Gesendet").click()`);
    await until(page, "location.pathname === '/all/sent' && subjects().includes('Photos from the summer party')");
  },
  "choosing the folder that is open": (page) => ask(page, `${drawer}.querySelector("nav [aria-current=page]").click()`),
  "the dimmed list": (page) => page.clickAt(380, 400),
  Escape: (page) => page.press("Escape"),
  "going back": (page) => page.run("history.back()"),
  "its button": (page) => ask(page, `${drawer}.querySelector("button[aria-label=Schließen]").click()`),
};
for (const [how, close] of Object.entries(closing)) {
  inBrowser(`the drawer closes with ${how}`, "/settings", phone, async (page) => {
    const mail = `all("nav").find((n) => n.getAttribute("aria-label") === "Seiten")?.querySelector("button")`;
    await until(page, mail);
    await ask(page, `${mail}.click()`);
    await until(page, rows);
    await ask(page, "all('[data-menu]')[0].click()");
    await until(page, drawer);
    assert.equal(await ask(page, `${drawer}.innerText.includes("Einstellungen")`), true);
    await close(page);
    await until(page, "!document.querySelector('dialog[open]') && !history.state?.drawer");
    // The page is still there, and one step back is the page before it.
    const chosen = how === "choosing a folder";
    assert.equal(await page.run("location.pathname"), chosen ? "/all/sent" : "/");
    await page.run("history.back()");
    await until(page, `location.pathname === '${chosen ? "/" : "/settings"}'`);
    assert.equal(await ask(page, "!!document.querySelector('dialog[open]')"), false);
  });
}

inBrowser("an account in the drawer shows its folders there", "/", phone, async (page) => {
  await until(page, rows);
  const open = async () => {
    await ask(page, "all('[data-menu]')[0].click()");
    await until(page, drawer);
  };
  await open();
  const row = (name, which) => `${drawer}.querySelector('[role=group][aria-label="${name}"] ${which}')`;
  await ask(page, `${row("Work", "[aria-expanded]")}.click()`);
  await until(page, `${row("Work", "span[title=Archiv]")}`); // and the drawer stays
  await ask(page, `${row("Work", "button[title]:not([aria-expanded])")}.click()`);
  await until(page, "!document.querySelector('dialog[open]') && heading() === 'Posteingang' && location.pathname === '/mailbox/200'");
  // On top is who is logged in, with the menu that computers have at the foot of the rail.
  await open();
  await ask(page, `${drawer}.querySelector("[aria-haspopup=menu][aria-label='Menü von robin']").click()`);
  await until(page, `${drawer}.querySelector("[role=menu]")`);
  await ask(page, `[...${drawer}.querySelectorAll("[role=menuitem]")].find((i) => i.innerText.trim() === "Über Scrinium").click()`);
  await until(page, "!document.querySelector('dialog[open]') && location.pathname === '/settings/about'");
});

inBrowser("filters", "/", wide, async (page, api) => {
  await until(page, rows);
  await click(page, "Ungelesen");
  await until(page, "button('Ungelesen').ariaPressed === 'true' && subjects().length === 12 && !subjects().includes('Re: January planning')");
  // Reading a message does not take it out of the list.
  await ask(page, "all('[data-list] li[data-message] button')[0].click()");
  await until(page, "document.body.innerText.includes('Hi everyone') && folders().innerText.includes('11')");
  assert.equal(await ask(page, "subjects()[0]"), "Christmas with Grandma: who is bringing what?");
  await happens(() => api.messages.find((m) => m.id === 1001).seen);
  await page.reload();
  await until(page, "button('Ungelesen').ariaPressed === 'true' && subjects().length === 12");
  await click(page, "Mit Anhang");
  await until(page, "subjects().includes('Slides for the presentation') && !subjects().includes('Audit on January 10')");
  await click(page, "Alle");
  await until(page, "subjects().includes('Re: January planning')");
});

inBrowser("shortcuts", "/", wide, async (page, api) => {
  await until(page, rows);
  const message = (id) => api.messages.find((m) => m.id === id);
  // As in fakeApi.ts, where the third account has no archive.
  const folders = (id) => ["inbox", "drafts", "sent", ...(message(id).accountId === 3 ? [] : ["archive"]), "junk", "trash"];
  const role = (id) => folders(id)[message(id).mailboxId % 100];
  /** What the API has got since. */
  const actions = () => api.asked.filter((a) => a.startsWith("POST /messages/actions")).map((a) => JSON.parse(a.split(" ").slice(2).join(" ")));
  await page.press("j");
  await until(page, "location.pathname === '/m/1001'");
  await page.press("j");
  await until(page, "location.pathname === '/m/1002'");
  await page.press("k");
  await until(page, "location.pathname === '/m/1001'");
  await page.press("s");
  await until(page, "button('Markieren')");
  await happens(() => !message(1001).flagged);
  await until(page, "document.body.innerText.includes('Hi everyone')");
  await until(page, "!document.querySelector('li[data-message=\"1001\"]').innerText.includes('Ungelesen')");
  await page.press("u");
  await until(page, "document.querySelector('li[data-message=\"1001\"]').innerText.includes('Ungelesen')");
  await page.press("e"); // the next one opens
  await until(page, "location.pathname === '/m/1002'");
  await page.press("#");
  await until(page, "location.pathname === '/m/1003'");
  await page.press("!");
  await until(page, "location.pathname === '/m/1004' && document.querySelector('[role=status]').innerText.includes('Spam-Ordner')");
  await happens(() => role(1003) === "junk");
  assert.deepEqual([1001, 1002, 1003].map(role), ["archive", "trash", "junk"]);
  assert.deepEqual(actions().map((a) => a.action), ["unflag", "unseen", "archive", "trash", "junk"]);
  await click(page, "Rückgängig");
  await until(page, "subjects().includes('Audit on January 10')");
  await happens(() => role(1003) === "inbox");

  await page.press("x");
  await until(page, "document.querySelector('[data-list]').innerText.includes('1 ausgewählt')");
  await page.press("Escape");
  await until(page, "!document.querySelector('[data-list]').innerText.includes('ausgewählt')");
  await page.press("Escape");
  await until(page, "location.pathname === '/'");
  await page.press("?");
  await until(page, "document.querySelector('dialog[open]')?.innerText.includes('Tastenkürzel')");
  await page.press("Escape");
  await until(page, "!document.querySelector('dialog[open]')");
  await page.press("/");
  await until(page, "document.activeElement.type === 'search'");
  await page.type("planning");
  await until(page, "subjects().join() === 'Re: January planning,January planning'");
  await page.press("Escape");
  await until(page, "location.pathname === '/'");

  for (const [key, start] of Object.entries({ r: "reply", a: "replyAll", f: "forward" })) {
    await page.press("j");
    await until(page, "/^\\/m\\//.test(location.pathname) && !button('Antworten').disabled");
    await page.press(key);
    await until(page, "location.pathname.startsWith('/compose/') && document.querySelector('textarea')");
    assert.equal(JSON.parse(api.asked.findLast((a) => a.startsWith("POST /drafts {")).slice(13)).mode, start);
    await click(page, "Schließen");
    await until(page, "/^\\/m\\//.test(location.pathname)"); // where the answer began
    await page.press("Escape");
    await until(page, "location.pathname === '/'");
  }
  await page.press("c");
  await until(page, "location.pathname.startsWith('/compose/')");
});

inBrowser("n and p go through a conversation", "/m/1139", wide, async (page) => {
  const active = "[...document.querySelectorAll('[data-item]')].filter((li) => li.className.includes('before:bg-accent')).map((li) => li.dataset.item).join()";
  await until(page, `${active} === "1139"`);
  await page.press("p");
  await until(page, `${active} === "1138" && document.querySelector('[data-item="1138"] button').ariaExpanded === "true"`);
  await page.press("p");
  await until(page, `${active} === "1137"`);
  await page.press("n");
  await until(page, `${active} === "1138"`);
});

inBrowser("selecting several, and taking it back", "/", wide, async (page, api) => {
  await until(page, rows);
  await ask(page, "[1001, 1003].forEach((id) => document.querySelector(`li[data-message='${id}'] input`).click())");
  await until(page, "document.querySelector('[data-list]').innerText.includes('2 ausgewählt')");
  await ask(page, "document.querySelector('[data-list] [role=toolbar] button[aria-keyshortcuts=e]').click()");
  await until(page, "!subjects().includes('Audit on January 10') || document.querySelector('dialog[open]')");
  // The third account has no archive, so it asks. The other message has gone there.
  await until(page, "document.querySelector('dialog[open]')?.innerText.includes('Club')");
  await page.press("Escape");
  await happens(() => api.messages.find((m) => m.id === 1001).mailboxId === 103);
  await click(page, "Rückgängig");
  await until(page, "subjects()[0].startsWith('Christmas')");
  await happens(() => api.messages.find((m) => m.id === 1001).mailboxId === 100);
});

inBrowser("selecting on a phone", "/", phone, async (page) => {
  await until(page, rows);
  await click(page, "Auswählen");
  await until(page, "button('Auswahl beenden')");
  await press(page, "document.querySelector('li[data-message=\"1002\"]')"); // anywhere in the row
  await until(page, "document.querySelector('[data-list]').innerText.includes('1 ausgewählt') && location.pathname === '/'");
  await click(page, "Auswahl beenden");
  await until(page, "button('Alle')");
  await press(page, "document.querySelector('li[data-message=\"1002\"]')");
  await until(page, "location.pathname === '/m/1002'");
  // Closing it leads back to its row.
  await click(page, "Zurück zur Liste");
  await until(page, "document.activeElement.closest('li')?.dataset.message === '1002'");
});

inBrowser("back from a message on a phone leads to the same place in the list", "/", { width: 390, height: 600 }, async (page) => {
  await until(page, rows);
  const scroller = "document.querySelector('[data-list] ul[aria-label]').parentElement";
  const row = "document.querySelector('li[data-message=\"1040\"] button')";
  await ask(page, `${scroller}.scrollTop = 3000`);
  await until(page, row);
  // Right after scrolling, before the browser has told the page about it.
  const before = await ask(page, `(${row}.scrollIntoView({ block: "center" }), ${scroller}.scrollTop)`);
  await ask(page, `${row}.click()`);
  await until(page, "location.pathname === '/m/1040'");
  await click(page, "Zurück zur Liste");
  await until(page, "location.pathname === '/' && document.activeElement.closest('li')?.dataset.message === '1040'");
  assert.equal(await ask(page, `${scroller}.scrollTop`), before);
});

inBrowser("the keyboard: rail, folders, list, message", "/m/1002", wide, async (page) => {
  await until(page, `${rows} && document.querySelector('[data-open] iframe')`);
  const where = `(() => {
    const el = document.activeElement;
    return rail().contains(el) ? "rail" : folders().contains(el) ? "folders" : el.closest("ul[aria-label]") ? "rows" : el.closest("[data-list]") ? "list" : el.role === "separator" ? "line" : el.closest("main") ? "message" : "elsewhere";
  })()`;
  const steps = [];
  for (let i = 0; i < 60 && steps.at(-1) !== "message"; i++) {
    await page.press("Tab");
    steps.push(await ask(page, where));
  }
  assert.deepEqual(steps.filter((s, i) => s !== steps[i - 1]), ["rail", "folders", "list", "rows", "line", "message"]);
  assert.equal(steps.filter((s) => s === "line").length, 1);
  assert.equal(steps.filter((s) => s === "rail").length, 1); // the arrow keys lead to the rest
  assert.ok(steps.filter((s) => s === "rows").length <= 2, "a row and its box");

  await ask(page, "rail().querySelector('[aria-current]').focus()");
  await page.press("ArrowDown");
  assert.equal(await ask(page, "document.activeElement.ariaLabel"), "Kalender");
  await until(page, "button('Mail').ariaLabel === 'Mail, 11 ungelesen'"); // the open message counts as read a moment later
  await page.press("Home");
  const names = [];
  for (let i = 0; i < 9; i++) {
    names.push(await ask(page, "document.activeElement.ariaLabel"));
    await page.press("ArrowDown");
  }
  assert.deepEqual(names, ["Neue Nachricht", "Neue Nachricht von", "Aktualisieren", "Mail, 11 ungelesen", "Kalender", "Kontakte", "Einstellungen", "Menü von robin", "Neue Nachricht"]);

  const row = "document.activeElement.closest('li')?.dataset.message";
  await ask(page, "document.querySelector('li[data-message=\"1002\"] button').focus()");
  await page.press("ArrowDown");
  await until(page, `${row} === "1003"`);
  await page.press("ArrowUp");
  await until(page, `${row} === "1002"`);
  await page.press("End"); // far below what is drawn
  await until(page, `Number(${row}) > 1080`);
  await page.press("Home");
  await until(page, `${row} === "1001"`);
  await page.press("Enter");
  await until(page, "location.pathname === '/m/1001'");
});

inBrowser("the refresh button turns while accounts are syncing", "/", wide, async (page, api) => {
  await until(page, rows);
  assert.equal(await ask(page, "button('Aktualisieren').ariaBusy"), null);
  await click(page, "Aktualisieren");
  await until(page, "button('Aktualisieren').ariaBusy === 'true'");
  await happens(() => api.refreshes() === 1);
  [1, 2, 3].forEach((accountId) => api.publish("account.status", { accountId, state: "idle", lastSuccess: "" }));
  await until(page, "button('Aktualisieren').ariaBusy === null");
});

inBrowser("what needs attention shows without a column", "/", { width: 1024 }, async (page, api) => {
  await until(page, rows);
  await until(page, "button('Mail').ariaLabel.endsWith('Problem mit Work')");
  api.fillOutbox();
  await ask(page, "all('[data-menu]')[0].click()");
  await until(page, `${drawer}?.innerText.includes("Postausgang")`);
  assert.ok(await ask(page, `${drawer}.innerText.includes("Der Server")`));
}, { stopped: [2] });

inBrowser("what a read-only account does not allow is not offered", "/m/1001", wide, async (page) => {
  await until(page, "document.body.innerText.includes('Hi everyone')");
  assert.deepEqual(await ask(page, "['Antworten', 'Archivieren', 'Löschen', 'In den Spam', 'Markierung entfernen'].map((name) => !!button(name))"), [true, false, false, false, false]);
  await page.press("!");
  await until(page, "document.querySelector('[role=status]').innerText.includes('nur zum Lesen') || document.querySelector('[role=status]').innerText.includes('nur gelesen') || document.querySelector('[role=status]').innerText.length > 5");
  assert.equal(await page.run("location.pathname"), "/m/1001");
}, { readOnly: [1] });

inBrowser("live updates", "/", wide, async (page, api) => {
  await until(page, rows);
  api.messages.push({ ...api.messages[0], id: 5000, subject: "Gerade eben", seen: false, receivedAt: "2026-12-24T08:00:01.000Z" });
  api.publish("mailbox.changed", { accountId: 1, mailboxId: 100 });
  await until(page, "subjects()[0] === 'Gerade eben' && folders().innerText.includes('13')");
});

inBrowser("previews appear without moving anything", "/", wide, async (page, api) => {
  const at = `[...document.querySelectorAll("[data-list] li[data-message] button > span, [data-list] li[data-message] button > span > span")].filter((s) => !s.closest("button > span:nth-child(3)")).map((s) => s.getBoundingClientRect()).map((r) => [r.top, r.height].join()).join(" ")`;
  const line = `document.querySelector('li[data-message="1010"] button > span:nth-child(3) > span').innerText`;
  const texts = api.messages.map((m) => m.snippet);
  api.messages.forEach((m) => (m.snippet = ""));
  await until(page, rows);
  api.publish("mailbox.previews", { accountId: 1, mailboxId: 100 });
  await until(page, `document.querySelector("[data-list] li[data-message] button > span:nth-child(3) > span").innerText === ""`);
  // In the middle of the list, with the focus in it.
  await ask(page, "(document.querySelector('[data-list] li[data-message]').closest('.overflow-y-auto').scrollTop = 130, true)");
  await until(page, `document.querySelector('li[data-message="1010"]')`);
  await ask(page, `(document.querySelector('li[data-message="1010"] button').focus({ preventScroll: true }), true)`);
  await quiet(api);
  const before = await ask(page, at);
  const asked = api.asked.length;
  api.messages.forEach((m, i) => (m.snippet = texts[i]));
  api.publish("mailbox.previews", { accountId: 1, mailboxId: 100 });
  await until(page, `${line} !== ""`);
  assert.equal(await ask(page, at), before);
  assert.equal(await ask(page, "document.querySelector('[data-list] li[data-message]').closest('.overflow-y-auto').scrollTop"), 130);
  assert.equal(await ask(page, "document.activeElement.closest('li')?.dataset.message"), "1010");
  // The numbers in the menu have not changed.
  assert.deepEqual(api.asked.slice(asked).filter((a) => a.startsWith("GET /mailboxes") || a === "GET /views"), []);
});

inBrowser("the number on the icon follows the inboxes", "/", { ...wide, before: "navigator.setAppBadge = async (n) => { window.badge = n; }; Object.defineProperty(Notification, 'permission', { get: () => 'granted' });" }, async (page) => {
  await until(page, `${rows} && window.badge === 12`);
  await ask(page, "all('[data-list] li[data-message] button')[0].click()");
  await until(page, "window.badge === 11");
}, { notified: true });

inBrowser("without conversations, each message is a line of its own", "/", wide, async (page) => {
  await until(page, `${rows} && subjects().filter((s) => s.endsWith("Print shop quote")).length === 2`);
  await ask(page, "document.querySelector('li[data-message=\"1139\"] button').click()");
  await until(page, "heading() === 'Re: Print shop quote' && document.querySelector('[data-open]').innerText.includes('Then I will order tomorrow.') && !button('Antworten').disabled");
  assert.equal(await ask(page, "document.querySelectorAll('[data-item]').length"), 0);
  // Its frame has no origin, so nothing in it could reach Scrinium. It scrolls by itself.
  await ask(page, "document.querySelector('li[data-message=\"1002\"] button').click()");
  await until(page, "document.querySelector('[data-open] iframe')");
  assert.equal(await ask(page, "document.querySelector('[data-open] iframe').sandbox.contains('allow-same-origin')"), false);
  assert.ok(await ask(page, "document.querySelector('[data-open] iframe').clientHeight > innerHeight / 3"));
}, { conversations: false });

inBrowser("a new message from another address", "/", wide, async (page, api) => {
  await until(page, rows);
  await click(page, "Neue Nachricht von");
  await until(page, "document.querySelector('[role=menu]')?.innerText.includes('treasurer@club.example')");
  await ask(page, "[...document.querySelectorAll('[role=menuitem]')].find((i) => i.innerText.includes('treasurer@')).click()");
  await until(page, "location.pathname.startsWith('/compose/')");
  assert.ok(api.asked.some((a) => a.includes('"accountId":3,"senderId":30')));
  // The folders stay as they were, also with an account.
  assert.equal(await ask(page, "current(folders())"), "Posteingänge");
});

for (const [name, size, least] of [["computers", wide, 44], ["phones", phone, 48]]) {
  inBrowser(`every target is large enough on ${name}`, "/", size, async (page) => {
    await until(page, rows);
    const small = tooSmall(least);
    assert.deepEqual(await ask(page, small), [], "list");
    await ask(page, "all('[data-list] li[data-message] button')[0].click()");
    await until(page, "document.body.innerText.includes('Hi everyone')");
    assert.deepEqual((await ask(page, small)).filter((s) => !/^(Anna Bennett|an Robin)/.test(s)), [], "message");
    if (least === 48) {
      await ask(page, "history.back()");
      await until(page, "all('[data-menu]').length === 1");
      await ask(page, "all('[data-menu]')[0].click()");
      await until(page, drawer);
      assert.deepEqual(await ask(page, small.replace("all(", `[...${drawer}.querySelectorAll(`).replace(').filter(', ')].filter(')), [], "drawer");
    }
  });
}
});
