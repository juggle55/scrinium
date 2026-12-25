// The pages of the mail in a real browser, with a made-up API. Skipped if there is no
// Chrome or Chromium, unless SCRINIUM_TEST_BROWSER is set.

import assert from "node:assert/strict";
import { after, before, describe, test } from "node:test";
import { Chrome, findChrome } from "./chrome.mjs";
import { serve } from "./screens.mjs";

const path = findChrome();
const skip = path || process.env.SCRINIUM_TEST_BROWSER ? false : "there is no Chrome or Chromium";
let chrome, server;
before(async () => {
  if (!skip) {
    [chrome, server] = await Promise.all([Chrome.start(path), serve()]);
  }
});
after(async () => {
  await Promise.all([chrome?.close(), server?.close()]);
});

const phone = { width: 390, height: 844 };
const wide = { width: 1440 };
const rows = "document.querySelectorAll('[data-list] li[data-message]').length > 0";

/** A test with a page of its own. */
function inBrowser(name, at, size, run, options) {
  test(name, { skip }, async () => {
    const { page, api } = await server.open(chrome, at, size, options);
    try {
      await run(page, api);
      assert.deepEqual(page.complaints(), []);
    } finally {
      await page.close();
    }
  });
}

/** Helpers that run on the page. A thing is visible if it takes up room and nothing hides it. */
const helpers = `
  window.visible = (el) => !!el && el.checkVisibility({ visibilityProperty: true }) && el.getBoundingClientRect().width > 1;
  window.all = (selector) => [...document.querySelectorAll(selector)].filter(visible);
  window.button = (name) => all("button, a[href]").find((b) => (b.getAttribute("aria-label") ?? b.innerText).split("\\n").some((line) => line.trim().startsWith(name)));
  window.rail = () => all("nav").find((n) => n.getAttribute("aria-label") === "Konten und Seiten");
  window.folders = () => all("nav").find((n) => n.getAttribute("aria-label") === "Ordner");
  window.current = (nav) => [...(nav?.querySelectorAll("[aria-current=page]") ?? [])].map((b) => (b.getAttribute("aria-label") ?? b.querySelector("span[title]")?.title ?? b.innerText).split(",")[0]).join("|");
  window.subjects = () => all("[data-list] li[data-message]").map((li) => li.querySelector("button > span:nth-child(2)").innerText);
  window.heading = () => all("h1").map((h) => h.innerText).join("|");
  true`;
/** Asks the page, which may have been loaded again. */
const ask = async (page, expression) => {
  await page.run("window.visible || (" + `(() => { ${helpers.replace(/true$/, "")} })()` + ", true)");
  return page.run(expression);
};
const until = async (page, expression) => {
  await ask(page, "true");
  await page.until(expression);
};
const click = async (page, name) => {
  await until(page, `button(${JSON.stringify(name)})`);
  await page.run(`button(${JSON.stringify(name)}).click()`);
};
/** Clicks as a mouse or a finger does, in the middle of something. */
const press = async (page, element) => {
  const [x, y] = await ask(page, `(() => { const r = (${element}).getBoundingClientRect(); return [r.x + r.width / 2, r.y + r.height / 2]; })()`);
  await page.clickAt(x, y);
};
const drawer = "document.querySelector('dialog[open] [data-drawer]')";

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
    await until(page, "document.body.innerText.includes('Hallo zusammen')");
    const open = width === "390" ? { ...shown, list: false, main: true, bottom: false, menu: false } : shown;
    assert.deepEqual(await ask(page, see), open);
    assert.equal(await ask(page, "heading()"), "Weihnachten bei Oma: wer bringt was mit?");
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
    await until(page, "document.body.innerText.includes('Hallo zusammen')");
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

inBrowser("an account in the rail shows its own folders, also after a reload", "/", wide, async (page) => {
  await until(page, rows);
  assert.equal(await ask(page, "current(rail())"), "Alle Konten");
  assert.equal(await ask(page, "current(folders())"), "Posteingänge");
  await click(page, "Privat, robin@example.org");
  const own = async () => {
    await until(page, "current(rail()) === 'Privat' && current(folders()) === 'Posteingang'");
    const names = await ask(page, "[...folders().querySelectorAll('span[title]')].map((s) => s.title)");
    assert.deepEqual(names.slice(1), ["Posteingang", "Entwürfe", "Gesendet", "Archiv", "Spam", "Papierkorb", "Rechnungen", "2025", "2026", "Reisen"]);
  };
  await own();
  assert.equal(await ask(page, "location.pathname"), "/mailbox/100");
  await page.reload();
  await own();

  await ask(page, "folders().querySelector('span[title=\"2026\"]').closest('button').click()");
  await until(page, "heading() === 'Rechnungen / 2026' && current(rail()) === 'Privat'");
  await ask(page, "history.back()");
  await own();

  await click(page, "Alle Konten");
  const every = () => until(page, "current(rail()) === 'Alle Konten' && current(folders()) === 'Posteingänge' && button('Markiert')");
  await every();
  await page.reload();
  await every();
});

inBrowser("the arrow of a kind opens it per account", "/", wide, async (page) => {
  await until(page, rows);
  const arrow = (name) => `button('${name} nach Konten')`;
  assert.deepEqual(await ask(page, `[${arrow("Posteingänge")}.ariaExpanded, ${arrow("Archiv")}.ariaExpanded]`), ["true", "false"]);
  await ask(page, `${arrow("Archiv")}.click()`);
  await until(page, `${arrow("Archiv")}.ariaExpanded === "true"`);
  // The third account has no archive.
  assert.equal(await ask(page, `${arrow("Archiv")}.closest("div").parentElement.innerText.replace(/\\s+/g, " ").trim()`), "Archiv Privat Arbeit");
  await ask(page, `${arrow("Archiv")}.closest("div").nextElementSibling.nextElementSibling.querySelector("button").click()`);
  const archive = async () => {
    await until(page, "location.pathname === '/all/archive/2' && subjects().join() === 'Protokoll vom November'");
    assert.equal(await ask(page, "current(rail())"), "Alle Konten");
    assert.equal(await ask(page, "current(folders())"), "Arbeit");
    assert.equal(await ask(page, "heading()"), "Archiv");
  };
  await archive();
  await page.reload();
  await archive(); // and the arrow has stayed open
  await click(page, "Markiert");
  await until(page, "subjects().length === 3");
  assert.deepEqual(await ask(page, "subjects()"), ["Weihnachten bei Oma: wer bringt was mit?", "Ihre Buchung: Lissabon, 14. bis 18. März", "Heizungswartung"]);
});

inBrowser("paused accounts and kinds that no account has are left out", "/", wide, async (page) => {
  await until(page, rows);
  const text = await ask(page, "folders().innerText");
  assert.ok(!text.includes("Archiv") && text.includes("Papierkorb"), text);
  assert.ok(await ask(page, "!!button('Arbeit, robin@firma.example, pausiert')"));
}, { paused: [1, 2] });

const closing = {
  "choosing a folder": async (page) => {
    await ask(page, `[...${drawer}.querySelectorAll("nav button")].find((b) => b.innerText.trim() === "Gesendet").click()`);
    await until(page, "location.pathname === '/all/sent' && subjects().includes('Fotos vom Sommerfest')");
  },
  "choosing the folder that is open": (page) => ask(page, `${drawer}.querySelector("nav [aria-current=page]").click()`),
  "the dimmed list": (page) => page.clickAt(380, 400),
  Escape: (page) => page.press("Escape"),
  "going back": (page) => page.run("history.back()"),
  "its button": (page) => ask(page, `${drawer}.querySelector("button[aria-label=Schließen]").click()`),
};
for (const [how, close] of Object.entries(closing)) {
  inBrowser(`the drawer closes with ${how}`, "/settings", phone, async (page) => {
    await click(page, "Mail");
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
  await ask(page, "all('[data-menu]')[0].click()");
  await until(page, drawer);
  await ask(page, `${drawer}.querySelector("button[aria-label^=Privat]").click()`);
  await until(page, `${drawer}?.innerText.includes("Rechnungen")`);
  await page.press("Escape");
  await until(page, "!document.querySelector('dialog[open]') && heading() === 'Posteingang' && location.pathname === '/mailbox/100'");
});

inBrowser("filters", "/", wide, async (page, api) => {
  await until(page, rows);
  await click(page, "Ungelesen");
  await until(page, "button('Ungelesen').ariaPressed === 'true' && subjects().length === 12 && !subjects().includes('Re: Planung Januar')");
  // Reading a message does not take it out of the list.
  await ask(page, "all('[data-list] li[data-message] button')[0].click()");
  await until(page, "document.body.innerText.includes('Hallo zusammen') && folders().innerText.includes('11')");
  assert.equal(await ask(page, "subjects()[0]"), "Weihnachten bei Oma: wer bringt was mit?");
  assert.equal(api.messages.find((m) => m.id === 1001).seen, true);
  await page.reload();
  await until(page, "button('Ungelesen').ariaPressed === 'true' && subjects().length === 12");
  await click(page, "Mit Anhang");
  await until(page, "subjects().includes('Folien für die Präsentation') && !subjects().includes('Kassenprüfung am 10. Januar')");
  await click(page, "Alle");
  await until(page, "subjects().includes('Re: Planung Januar')");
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
  assert.equal(message(1001).flagged, false);
  await until(page, "document.body.innerText.includes('Hallo zusammen')");
  await until(page, "!document.querySelector('li[data-message=\"1001\"]').innerText.includes('Ungelesen')");
  await page.press("u");
  await until(page, "document.querySelector('li[data-message=\"1001\"]').innerText.includes('Ungelesen')");
  await page.press("e"); // the next one opens
  await until(page, "location.pathname === '/m/1002'");
  await page.press("#");
  await until(page, "location.pathname === '/m/1003'");
  await page.press("!");
  await until(page, "location.pathname === '/m/1004' && document.querySelector('[role=status]').innerText.includes('Spam-Ordner')");
  assert.deepEqual([1001, 1002, 1003].map(role), ["archive", "trash", "junk"]);
  assert.deepEqual(actions().map((a) => a.action), ["unflag", "unseen", "archive", "trash", "junk"]);
  await click(page, "Rückgängig");
  await until(page, "subjects().includes('Kassenprüfung am 10. Januar')");
  assert.equal(role(1003), "inbox");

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
  await page.type("planung");
  await until(page, "subjects().join() === 'Re: Planung Januar,Planung Januar'");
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
  await until(page, "!subjects().includes('Kassenprüfung am 10. Januar') || document.querySelector('dialog[open]')");
  // The third account has no archive, so it asks. The other message has gone there.
  await until(page, "document.querySelector('dialog[open]')?.innerText.includes('Verein')");
  await page.press("Escape");
  assert.equal(api.messages.find((m) => m.id === 1001).mailboxId, 103);
  await click(page, "Rückgängig");
  await until(page, "subjects()[0].startsWith('Weihnachten')");
  assert.equal(api.messages.find((m) => m.id === 1001).mailboxId, 100);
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

inBrowser("the keyboard: rail, folders, list, message", "/m/1002", wide, async (page) => {
  await until(page, `${rows} && document.querySelector('[data-open] iframe')`);
  const where = `(() => {
    const el = document.activeElement;
    return rail().contains(el) ? "rail" : folders().contains(el) ? "folders" : el.closest("ul[aria-label]") ? "rows" : el.closest("[data-list]") ? "list" : el.closest("main") ? "message" : "elsewhere";
  })()`;
  const steps = [];
  for (let i = 0; i < 60 && steps.at(-1) !== "message"; i++) {
    await page.press("Tab");
    steps.push(await ask(page, where));
  }
  assert.deepEqual(steps.filter((s, i) => s !== steps[i - 1]), ["rail", "folders", "list", "rows", "message"]);
  assert.equal(steps.filter((s) => s === "rail").length, 1); // the arrow keys lead to the rest
  assert.ok(steps.filter((s) => s === "rows").length <= 2, "a row and its box");

  await ask(page, "rail().querySelector('[aria-current]').focus()");
  await page.press("ArrowDown");
  assert.equal(await ask(page, "document.activeElement.ariaLabel"), "Privat, robin@example.org");
  await page.press("ArrowUp");
  await page.press("ArrowUp");
  assert.equal(await ask(page, "document.activeElement.ariaLabel"), "Aktualisieren");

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
  assert.equal(api.refreshes(), 1);
  [1, 2, 3].forEach((accountId) => api.publish("account.status", { accountId, state: "idle", lastSuccess: "" }));
  await until(page, "button('Aktualisieren').ariaBusy === null");
});

inBrowser("what needs attention shows without a column", "/", { width: 1024 }, async (page, api) => {
  await until(page, rows);
  await until(page, "button('Arbeit, robin@firma.example, Der Server')");
  api.fillOutbox();
  await ask(page, "all('[data-menu]')[0].click()");
  await until(page, `${drawer}?.innerText.includes("Postausgang")`);
  assert.ok(await ask(page, `${drawer}.innerText.includes("Der Server")`));
}, { stopped: [2] });

inBrowser("what a read-only account does not allow is not offered", "/m/1001", wide, async (page) => {
  await until(page, "document.body.innerText.includes('Hallo zusammen')");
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
  await until(page, `${rows} && subjects().filter((s) => s.endsWith("Angebot Druckerei")).length === 2`);
  await ask(page, "document.querySelector('li[data-message=\"1139\"] button').click()");
  await until(page, "heading() === 'Re: Angebot Druckerei' && document.querySelector('[data-open]').innerText.includes('Dann bestelle ich morgen.') && !button('Antworten').disabled");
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
  await until(page, "document.querySelector('[role=menu]')?.innerText.includes('kasse@verein.example')");
  await ask(page, "[...document.querySelectorAll('[role=menuitem]')].find((i) => i.innerText.includes('kasse@')).click()");
  await until(page, "location.pathname.startsWith('/compose/')");
  assert.ok(api.asked.some((a) => a.includes('"accountId":3,"senderId":30')));
  // The folders stay as they were, also with an account.
  assert.equal(await ask(page, "current(rail())"), "Alle Konten");
});

for (const [name, size, least] of [["computers", wide, 44], ["phones", phone, 48]]) {
  inBrowser(`every target is large enough on ${name}`, "/", size, async (page) => {
    await until(page, rows);
    // Links in a sentence, and what is next to a larger target that does the same, do not count.
    const small = `all("button, a[href], select").filter((b) => {
      const r = b.getBoundingClientRect();
      const box = b.closest("[data-list] ul, [data-list] [role=group]")?.getBoundingClientRect();
      if (b.disabled || r.bottom > innerHeight - 1 || r.top < 1 || r.right > innerWidth - 1 || (box && r.right > box.right)) return false;
      const reach = ${least} / 2 - 1;
      const [x, y] = [r.x + r.width / 2, r.y + r.height / 2];
      return [[0, -reach], [0, reach], ...(r.width < ${least} ? [[-reach, 0], [reach, 0]] : [])].some(([dx, dy]) => {
        const hit = document.elementFromPoint(x + dx, y + dy);
        return hit && !b.contains(hit) && !(hit.closest("[data-floating]"));
      });
    }).map((b) => (b.ariaLabel ?? b.innerText).trim().slice(0, 40) + " " + Math.round(b.getBoundingClientRect().width) + "x" + Math.round(b.getBoundingClientRect().height))`;
    assert.deepEqual(await ask(page, small), [], "list");
    await ask(page, "all('[data-list] li[data-message] button')[0].click()");
    await until(page, "document.body.innerText.includes('Hallo zusammen')");
    assert.deepEqual((await ask(page, small)).filter((s) => !/^(Anna Berger|an Robin)/.test(s)), [], "message");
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
