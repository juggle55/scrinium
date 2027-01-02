// The menu around every page in a real browser, with a made-up API: the rail with the parts, and the column
// with all accounts, each account, and what others share. See browser.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, drawer, inBrowser, phone, tooSmall, until, wide } from "../browser.mjs";
import { at } from "../settings.mjs";

const rows = "document.querySelectorAll('[data-list] li[data-message]').length > 0";
const items = "[...document.querySelectorAll('[role=menuitem]')].map((i) => i.innerText.trim().split('\\n')[0])";
const choose = (page, name) => ask(page, `[...document.querySelectorAll("[role=menuitem]")].find((i) => i.innerText.includes(${JSON.stringify(name)})).click()`);

const homes = {
  "one account": [{ accounts: 1 }, ["Alle Konten", "Konten"], ["Personal"]],
  "three accounts": [{}, ["Alle Konten", "Konten"], ["Personal", "Work", "Club"]],
  "shares, a paused account and one with trouble": [
    { sharedMail: true, stopped: [2], paused: [3], tasks: true }, ["Alle Konten", "Konten", "Geteilt"], ["Personal", "Work", "Club", "Choir office, geteilt von anna", "Bills, geteilt von tom"],
  ],
  "only shares": [{ sharedMail: true, accounts: 0 }, ["Alle Konten", "Geteilt"], ["Choir office, geteilt von anna", "Bills, geteilt von tom"]],
};

describe("the menu", { concurrency: 4 }, () => {
for (const [what, [options, parts, names]] of Object.entries(homes)) {
  for (const [width, dark] of [[390, true], [768, false], [1024, true], [1280, false], [1440, true]]) {
    inBrowser(`${what} at ${width} px${dark ? ", dark" : ""}`, "/", { width, height: 900, dark }, async (page) => {
      const small = width < 1200;
      // Without a mail account, the page says so and has no list.
      await until(page, options.accounts === 0 ? "document.querySelector('main, [role=main]')" : rows);
      if (small) {
        await until(page, "all('[data-menu]').length > 0");
        await ask(page, "all('[data-menu]')[0].click()");
        await until(page, drawer);
      }
      const column = small ? drawer : "folders()";
      await until(page, `${column}.querySelectorAll("[role=group]").length === ${names.length}`);
      assert.deepEqual(await ask(page, `[...${column}.querySelectorAll("section")].map((s) => s.ariaLabel)`), parts);
      assert.deepEqual(await ask(page, `[...${column}.querySelectorAll("section h2")].map((h) => h.innerText.toLowerCase())`), parts.map((p) => p.toLowerCase()));
      assert.deepEqual(await ask(page, `[...${column}.querySelectorAll("[role=group]")].map((g) => g.ariaLabel)`), names);
      // The round buttons: 28 px, and 32 for fingers.
      assert.deepEqual(await ask(page, `[...new Set([...${column}.querySelectorAll("[role=group] button[title] span[style*=width]")].map((s) => s.getBoundingClientRect().width))]`), [width === 390 ? 32 : 28]);
      assert.equal(await ask(page, `[${column}, document.documentElement].every((e) => e.scrollWidth <= e.clientWidth + 1)`), true);
      if (options.stopped) {
        await until(page, `${column}.querySelector("[aria-label=Work]").innerText.includes("Der Server hat die Anmeldung abgelehnt.")`);
        assert.ok(await ask(page, `${column}.querySelector("[aria-label=Club]").innerText.includes("pausiert")`));
      }
      if (!small) {
        assert.deepEqual(await ask(page, tooSmall(44)), []);
      }
      if (width > 390) {
        // From top to bottom, whatever is open.
        const rail = await ask(page, `[...document.querySelector("nav[aria-label^=Hauptmen]").querySelectorAll("button")].map((b) => b.ariaLabel.split(",")[0])`);
        assert.deepEqual(rail.filter((l) => !l.startsWith("Neue Nachricht")), ["Aktualisieren", "Mail", "Kalender", ...(options.tasks ? ["Aufgaben"] : []), "Kontakte", "Einstellungen", "Menü von robin"]);
      }
    }, options);
  }
}

inBrowser("the rail creates what the open part is for", "/", { width: 1024 }, async (page) => {
  await until(page, rows);
  const top = "rail().querySelector('button')";
  const y = `Math.round(button("Aktualisieren").getBoundingClientRect().top)`;
  const before = await ask(page, y);
  const seen = [];
  for (const part of ["Mail", "Kalender", "Aufgaben", "Kontakte"]) {
    await click(page, part);
    await until(page, `current(rail()) === "${part}" && ${top}.ariaLabel.startsWith("Neue")`);
    seen.push(await ask(page, `${top}.ariaLabel`));
    // Once: the pages have no button of their own for it.
    assert.equal(await ask(page, `all("button").filter((b) => (b.ariaLabel ?? b.innerText.trim()) === ${top}.ariaLabel).length`), 1, part);
  }
  assert.deepEqual(seen, ["Neue Nachricht", "Neuer Termin", "Neue Aufgabe", "Neuer Kontakt"]);
  await click(page, "Neuer Kontakt");
  await until(page, "heading() === 'Neuer Kontakt'");
  await ask(page, "history.back()");
  await until(page, "heading() !== 'Neuer Kontakt'"); // or going back could still come after the click
  // There is nothing to create in the settings, and still nothing moves.
  await click(page, "Einstellungen");
  await until(page, `${top}.ariaLabel === "Aktualisieren"`);
  assert.equal(await ask(page, y), before);
}, { tasks: true });

inBrowser("other senders: with the arrow, a right click, and a finger that stays", "/", { width: 1024, finger: true }, async (page, api) => {
  await until(page, rows);
  const menu = "document.querySelector('[role=menu]')";
  const closed = async () => {
    await page.press("Escape");
    await until(page, `!${menu}`);
  };
  await click(page, "Neue Nachricht von");
  await until(page, menu);
  assert.deepEqual((await ask(page, items)).map((i) => /<(.*)>/.exec(i)?.[1]), ["robin@example.org", "robin.taylor@example.org", "robin@company.example", "treasurer@club.example"]);
  await closed();
  assert.equal(await ask(page, `button("Neue Nachricht").dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true }))`), false); // not that of the browser
  await until(page, menu);
  await closed();

  const [x, y] = await ask(page, `(() => { const r = button("Neue Nachricht").getBoundingClientRect(); return [r.x + 15, r.y + 15]; })()`);
  await page.fingers([[x, y]]);
  await until(page, menu);
  await page.fingers([]);
  await new Promise((resolve) => setTimeout(resolve, 200));
  assert.equal(await ask(page, `!!${menu} && location.pathname === "/"`), true); // the end is no click
  await choose(page, "treasurer@");
  await until(page, "location.pathname.startsWith('/compose/')");
  assert.ok(api.asked.some((a) => a.includes('"accountId":3,"senderId":30')));
});

inBrowser("a short tap writes at once", "/", { width: 1024, finger: true }, async (page) => {
  await until(page, rows);
  const [x, y] = await ask(page, `(() => { const r = button("Neue Nachricht").getBoundingClientRect(); return [r.x + 15, r.y + 15]; })()`);
  await page.fingers([[x, y]], []);
  await until(page, "location.pathname.startsWith('/compose/') && !document.querySelector('[role=menu]')");
});

inBrowser("the menu of the user", "/", wide, async (page, api) => {
  await until(page, rows);
  const open = async () => {
    await click(page, "Menü von robin");
    await until(page, "document.querySelector('[role=menu]')");
  };
  await open();
  assert.deepEqual(await ask(page, items), ["Tastenkürzel", "Einstellungen", "Über Scrinium", "robin abmelden"]);
  assert.equal(await ask(page, "(() => { const r = document.querySelector('[role=menu]').getBoundingClientRect(); return r.top >= 0 && r.bottom <= innerHeight && r.left >= 0; })()"), true);
  await choose(page, "Tastenkürzel");
  await until(page, "document.querySelector('dialog[open]')?.innerText.includes('Tastenkürzel')");
  await page.press("Escape");
  await until(page, "!document.querySelector('dialog[open]')");
  await open();
  await choose(page, "Über Scrinium");
  await until(page, at("/settings/about"));
  await open();
  await choose(page, "abmelden");
  await until(page, "document.querySelector('input[type=password]')");
  assert.ok(api.asked.includes("POST /auth/logout"));
});

inBrowser("the numbers are those of the inboxes, and follow them", "/", wide, async (page) => {
  await until(page, rows);
  const number = (name) => `Number(/^(\\d+) ungelesen/m.exec([...[...folders().querySelectorAll("section > div, section > [role=group] > div:first-child")].find((r) => r.innerText.includes("${name}")).querySelectorAll(".sr-only")].map((s) => s.textContent).join("\\n"))?.[1] ?? 0)`;
  const all = `[${number("Posteingänge")}, ${number("Personal")}, ${number("Work")}, ${number("Club")}, Number(/\\d+/.exec(button("Mail").ariaLabel)?.[0])]`;
  await until(page, `${all}.join() === "12,7,4,1,12"`);
  await ask(page, "document.querySelector('li[data-message=\"1001\"] button').click()");
  await until(page, `${all}.join() === "11,6,4,1,11"`);
});

inBrowser("what is open is forgotten with the user", "/", wide, async (page) => {
  await until(page, rows);
  await click(page, "Ordner von Work");
  const kept = "localStorage.getItem('scrinium.openAccounts')";
  assert.deepEqual(JSON.parse(await page.run(kept)), ["1", "2"]);
  await click(page, "Menü von robin");
  await until(page, "document.querySelector('[role=menu]')");
  await choose(page, "abmelden");
  await until(page, `document.querySelector('input[type=password]') && ${kept} === null`);
});

inBrowser("the list shows whose mail it is only where there are several accounts", "/", wide, async (page) => {
  const marks = "[...document.querySelectorAll('li[data-message]')].slice(0, 4).map((li) => li.querySelector('[data-account] > .sr-only')?.innerText ?? '').join()";
  await until(page, `${marks} === "Personal,Personal,Club,Work"`);
  assert.equal(await ask(page, "document.querySelector('li[data-message] [data-account] > span').getBoundingClientRect().width"), 20);
  await click(page, "Work");
  await until(page, `location.pathname === "/mailbox/200" && ${rows} && ${marks} === ",,,"`);
});

inBrowser("with one account, no row says whose it is", "/", phone, async (page) => {
  await until(page, rows);
  assert.equal(await ask(page, "document.querySelectorAll('li[data-message] [data-account] > .sr-only').length"), 0);
}, { accounts: 1 });
});
