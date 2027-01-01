// The form for writing in a real browser: where it is, where it leads, and what it does.
// Part of screens.test.mjs. writing.test.mjs tests that nothing is lost.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, drawer, happens, inBrowser, phone, press, tooSmall, until, wide } from "../browser.mjs";
import { answer, atOnce, choose, closeForm, field, loaded, never, notice, path, stored, visit, words } from "../writing.mjs";

const form = "document.querySelector('main form[aria-label=\"Nachricht schreiben\"]')";
const to = "document.querySelector('[data-compose] input[aria-label=An]')";
const row = (id) => `document.querySelector('li[data-message="${id}"]')`;
const marked = "document.querySelector('[data-list] li[data-message] [aria-current]')?.closest('li').dataset.message";
const focusedRow = "document.activeElement.closest('li')?.dataset.message";
const editor = "document.querySelector('[data-editor]')";
/** A draft that is there already. */
const draft = (more = {}) => ({
  id: 7, accountId: 1, senderId: 10, to: "Anna Bennett <anna@example.org>, ", cc: "", bcc: "", subject: "Potato salad", text: "Hello Anna,\n\nI will bring some.\n",
  rich: null, attachments: [], updatedAt: "2026-12-24T07:00:00Z", notice: "", edited: true, ...more,
});

describe("writing a message", { concurrency: 4 }, () => {
// --- where it is ---------------------------------------------------------------------

for (const width of [390, 768, 1024, 1280, 1440, 1600]) {
  inBrowser(`the form and what is around it at ${width} px`, "/", { width, height: 844, ...never }, async (page) => {
    await until(page, loaded);
    await ask(page, `${row(1001)}.querySelector("button").click()`);
    await answer(page);
    const see = await ask(page, `({
      rail: !!rail(), folders: !!folders(), list: all("[data-list]").length === 1, bottom: all("nav").some((n) => n.getAttribute("aria-label") === "Seiten"),
      floating: all("[data-floating]").length, today: document.body.innerText.includes("Donnerstag, 24. Dezember"), mains: all("main, [role=main]").length, form: visible(${form}),
      tools: !!document.querySelector("[data-tools]"), sideways: document.documentElement.scrollWidth > innerWidth,
    })`);
    const phone = width < 768;
    assert.deepEqual(see, { rail: !phone, folders: width >= 1200, list: !phone, bottom: false, floating: 0, today: width === 1600, mains: 1, form: true, tools: phone, sideways: false });
    // The bar on top has what the brief says, and nothing is cut off.
    const names = await ask(page, `[...${form}.querySelectorAll("header button, [role=toolbar] button")].filter(visible).map((b) => b.ariaLabel ?? b.innerText.trim())`);
    assert.deepEqual(names, phone ? ["Schließen", "Senden", "Mehr"] : ["Senden", "Anders senden", "Dateien anhängen", "Formatierung", "Mehr", ...(width < 1024 ? [] : ["Verwerfen"]), "Schließen"]);
    assert.equal(await ask(page, "(() => { const s = document.querySelector('[data-state]'); return s.scrollWidth <= s.clientWidth && s.scrollHeight <= s.clientHeight; })()"), true);
    assert.equal(await ask(page, "[...document.querySelectorAll('h1')].map((h) => h.textContent).join('|')"), "Re: Christmas with Grandma: who is bringing what?");
    if (!phone) {
      assert.equal(await ask(page, marked), "1001"); // where the answer began
    }
  });
}

for (const width of [320, 390, 768, 1024, 1440]) {
  inBrowser(`long names and addresses do not scroll the form sideways at ${width} px`, "/", { width, height: 700, ...never }, async (page, api) => {
    await until(page, loaded);
    api.drafts.push(draft({ to: `anna.${"b".repeat(80)}@example.org`, cc: "c@example.org", subject: "S".repeat(200), text: "w".repeat(300), attachments: [{ id: 1, name: `${"f".repeat(100)}.pdf`, type: "", size: 48_000 }], notice: "copyRefused" }));
    await visit(page, "/compose/7");
    await until(page, `visible(${field})`);
    const out = `[document.documentElement.scrollWidth - innerWidth, ...all("main, main *").filter((el) => !el.matches("input, select") && el.scrollWidth > el.clientWidth + 1 && !/hidden|clip/.test(getComputedStyle(el).overflowX) && getComputedStyle(el).display !== "inline").map((el) => el.outerHTML.slice(0, 120))]`;
    assert.deepEqual(await ask(page, out), [0]);
  }, { long: true });
}

/** From where, what opens the form, its address, and what is marked beside it. */
const places = {
  "the inboxes": ["/", (page) => click(page, "Neue Nachricht"), "/compose/1", "Posteingänge", "/"],
  "a folder": ["/mailbox/100", (page) => click(page, "Neue Nachricht"), "/mailbox/100/compose/1", "Posteingang", "/mailbox/100"],
  "a view of one account": ["/all/sent/1", (page) => click(page, "Neue Nachricht"), "/all/sent/1/compose/1", "Gesendet", "/all/sent/1"],
  "a contact": ["/contacts/2", async (page) => { await until(page, "all('main a[href^=\"mailto:\"], main button').length > 3"); await ask(page, "all('main button').find((b) => /schreib/i.test(b.ariaLabel ?? b.title ?? b.innerText) || /@/.test(b.innerText)).click()"); }, "/contacts/2/compose/1", undefined, "/contacts/2"],
  "the drafts": ["/drafts", async (page) => { await until(page, "button('Potato salad')"); await click(page, "Potato salad"); }, "/drafts/compose/7", "Entwürfe", "/drafts"],
};
for (const [from, [start, open, address, chosen, back]] of Object.entries(places)) {
  inBrowser(`the address of the form keeps ${from}, and closing leads back there`, "/settings", { ...wide, ...never }, async (page, api) => {
    if (address.endsWith("7")) {
      api.drafts.push(draft());
    }
    await until(page, "heading() !== ''");
    await visit(page, start);
    await until(page, path(start));
    await open(page);
    await until(page, `${path(address)} && visible(${field})`);
    assert.equal(await ask(page, "all('[data-list]').length"), start === "/drafts" ? 0 : 1);
    const beside = async () => chosen && assert.equal(await ask(page, "current(folders())"), chosen);
    await beside();
    await page.reload();
    await until(page, `${path(address)} && visible(${field})`);
    await beside();
    await closeForm(page);
    await until(page, path(back));
    // One step back for each page that the user has seen.
    await page.run("history.back()");
    await until(page, path("/settings"));
  });
}

inBrowser("the form next to the outbox and the search", "/outbox", { ...wide, ...never }, async (page, api) => {
  api.drafts.push(draft());
  await until(page, "heading() === 'Postausgang'");
  await click(page, "Neue Nachricht");
  await until(page, `${path("/outbox/compose/1")} && visible(${field})`);
  await closeForm(page);
  await until(page, path("/outbox"));
  await page.press("/");
  await until(page, "document.activeElement.type === 'search'");
  await page.type("planning");
  await until(page, "subjects().length === 2");
  await ask(page, "all('[data-list] li[data-message] button')[0].click()");
  await answer(page);
  await until(page, path("/search/compose/2"));
  assert.equal(await ask(page, "subjects().length"), 2);
  // Another search does not close what is being written.
  await ask(page, "document.querySelector('input[type=search]').select()");
  await page.type("audit");
  await until(page, "subjects().join() === 'Audit on January 10'");
  assert.ok(await ask(page, `${field}.value.startsWith(${JSON.stringify(words)})`));
  await click(page, "Schließen"); // that of the search comes first on the page
  await until(page, path("/outbox"));
  await stored(page, api, 2);
});

inBrowser("the address of a form alone has the inbox beside it", "/compose/7", { ...wide, ...never }, async (page, api) => {
  // Not there yet: it says so, and leads back.
  await until(page, "document.querySelector('[data-compose] [role=alert]')?.innerText.includes('gibt es nicht mehr')");
  api.drafts.push(draft());
  await page.reload();
  await until(page, `visible(${field}) && ${loaded}`);
  assert.equal(await ask(page, "current(folders())"), "Posteingänge");
  await closeForm(page);
  await until(page, path("/"));
});

inBrowser("the form next to the calendar, in the place of an event", "/calendar/week/2026-12-24", { ...wide, ...never }, async (page, api) => {
  api.drafts.push(draft());
  await until(page, "document.querySelector('[data-event]')");
  await visit(page, "/calendar/week/2026-12-24/compose/7");
  await until(page, `visible(${form})`);
  assert.ok(await ask(page, "all('[data-event]').length > 3 && all('main').length === 1"));
  await ask(page, "button('Senden').focus()");
  for (const key of ["m", "t", "j", "c", "Escape"]) {
    await page.press(key);
  }
  assert.equal(await page.run("location.pathname"), "/calendar/week/2026-12-24/compose/7");
  await closeForm(page);
  await until(page, path("/calendar/week/2026-12-24"));
});

inBrowser("after an answer, one step back per page: message, contact", "/contacts", { ...wide, ...never }, async (page) => {
  await until(page, "document.querySelector('li[data-contact]')");
  await ask(page, "[...document.querySelectorAll('li[data-contact]')].find((li) => li.innerText.includes('Anna Bennett')).querySelector('button').click()");
  await until(page, "all('main button').some((b) => b.innerText.includes('Christmas with Grandma'))");
  const contact = await page.run("location.pathname");
  await ask(page, "all('main button').find((b) => b.innerText.includes('Christmas with Grandma')).click()");
  await until(page, path("/mailbox/100/m/1001"));
  await answer(page);
  await until(page, path("/mailbox/100/compose/1"));
  await closeForm(page);
  await until(page, path("/mailbox/100/m/1001"));
  await page.run("history.back()");
  await until(page, path(contact));

  // Another message from the list takes the place of both, and still leads to the contact.
  await page.run("history.forward()");
  await until(page, path("/mailbox/100/m/1001"));
  await answer(page);
  await until(page, "document.querySelector('li[data-message=\"1002\"]')");
  await ask(page, `${row(1002)}.querySelector("button").click()`);
  await until(page, path("/mailbox/100/m/1002"));
  await until(page, "button('Antworten') && !button('Antworten').disabled");
  await ask(page, "document.activeElement.blur()");
  await page.press("Escape");
  await until(page, path(contact));
});

inBrowser("the list keeps its place and its filter", "/", { ...wide, ...never }, async (page) => {
  await until(page, loaded);
  await click(page, "Ungelesen");
  await until(page, "subjects().length === 12");
  await ask(page, `${row(1003)}.querySelector("button").click()`);
  await until(page, path("/m/1003"));
  const scroller = "document.querySelector('[data-list] ul[aria-label]').parentElement";
  const before = await ask(page, `(${scroller}.scrollTop = 200, ${scroller}.scrollTop)`);
  assert.ok(before > 0);
  await answer(page);
  assert.equal(await ask(page, `${scroller}.scrollTop`), before);
  assert.equal(await ask(page, "button('Ungelesen').ariaPressed"), "true");
  assert.ok(await ask(page, "subjects().includes('Audit on January 10')")); // read meanwhile
  // Another filter does not close the form, and stays when it is closed.
  const everything = "all('[data-list] [role=group] button')[0]";
  await ask(page, `${everything}.click()`);
  await until(page, "subjects().includes('Re: January planning')");
  assert.ok(await ask(page, `${field}.value.startsWith(${JSON.stringify(words)})`));
  await closeForm(page);
  await until(page, `${path("/m/1003")} && ${everything}.ariaPressed === 'true'`);
  await until(page, `${focusedRow} === "1003"`);
});

inBrowser("the folders open over the form", "/", { width: 1024, ...never }, async (page, api) => {
  await until(page, loaded);
  await ask(page, `${row(1001)}.querySelector("button").click()`);
  await answer(page);
  const open = async () => {
    await ask(page, "all('[data-menu]')[0].click()");
    await until(page, drawer);
  };
  await open();
  await page.press("Escape");
  await until(page, `!${drawer}`);
  await open();
  await page.run("history.back()"); // closes only the folders
  await until(page, `!${drawer}`);
  assert.ok(await ask(page, `${field}.value.startsWith(${JSON.stringify(words)})`));
  await open();
  api.setDown(true);
  await ask(page, `[...${drawer}.querySelectorAll("nav button")].find((b) => b.innerText.trim() === "Gesendet").click()`);
  // The form says why it stays, and nothing covers that.
  await until(page, `!${drawer} && document.querySelector('[data-compose] [role=alert]')`);
  api.setDown(false);
  await open();
  await ask(page, `[...${drawer}.querySelectorAll("nav button")].find((b) => b.innerText.trim() === "Gesendet").click()`);
  await until(page, path("/all/sent"));
  await stored(page, api);
  await page.run("history.back()");
  await until(page, `${path("/compose/1")} && visible(${field})`);
  // A new message from there leads back to the same page.
  await click(page, "Neue Nachricht");
  await until(page, path("/compose/2"));
  await closeForm(page);
  await until(page, path("/m/1001"));
  await page.run("history.back()");
  await until(page, path("/"));
});

inBrowser("without a list, the form itself opens the folders", "/", { width: 1024, ...never }, async (page, api) => {
  await until(page, loaded);
  api.drafts.push(draft());
  await visit(page, "/drafts");
  await until(page, "button('Potato salad')");
  await click(page, "Potato salad");
  await until(page, `visible(${field}) && all('[data-compose] [data-menu]').length === 1`);
  await ask(page, `(${field}.focus(), 1)`);
  await page.type(words);
  await ask(page, "all('[data-menu]')[0].click()");
  await until(page, drawer);
  await ask(page, `[...${drawer}.querySelectorAll("nav button")].find((b) => b.innerText.trim() === "Gesendet").click()`);
  await until(page, path("/all/sent"));
  await stored(page, api, 7);
});

// --- the keyboard ----------------------------------------------------------------------

inBrowser("shortcuts for messages do nothing while the form is open", "/", { ...wide, ...never }, async (page, api) => {
  await until(page, loaded);
  await ask(page, `${row(1001)}.querySelector("button").click()`);
  await answer(page);
  const before = JSON.stringify(api.messages);
  const asked = () => api.asked.filter((a) => /^POST \/(messages\/actions|drafts )/.test(a));
  const count = asked();
  for (const [where, focus] of Object.entries({
    "on a button": "button('Dateien anhängen').focus()",
    "in the list": `${row(1003)}.querySelector("button").focus()`,
    nowhere: "document.activeElement.blur()",
  })) {
    await ask(page, focus);
    for (const key of ["e", "#", "!", "u", "s", "x", "r", "a", "f", "j", "k", "n", "p", "Escape"]) {
      await page.press(key);
    }
    assert.equal(await page.run("location.pathname"), "/compose/1", where);
    assert.equal(await ask(page, "document.querySelector('[data-list]').innerText.includes('ausgewählt') || !!document.querySelector('dialog[open]')"), false, where);
  }
  assert.deepEqual(JSON.parse(JSON.stringify(api.messages)), JSON.parse(before));
  assert.deepEqual(asked(), count);
  // In a field, they are letters.
  await ask(page, `(${field}.focus(), ${field}.select())`);
  for (const key of ["e", "s", "u", "r", "j"]) {
    await page.press(key);
  }
  assert.equal(await ask(page, `${field}.value`), "esurj");
  // Afterwards, they work again.
  await closeForm(page);
  await until(page, `${path("/m/1001")} && button('Antworten') && !button('Antworten').disabled`);
  await page.press("j");
  await until(page, path("/m/1002"));
});

inBrowser("Ctrl+Enter sends from every field, and Enter from none", "/m/1001", { ...wide, ...never }, async (page, api) => {
  for (const focus of [field, to, "document.querySelector('[data-compose] input[aria-label=Betreff]')", "button('Dateien anhängen')"]) {
    await answer(page);
    const sent = api.queued.size;
    await ask(page, `${focus}.focus()`);
    if (focus !== field && !focus.startsWith("button")) {
      await page.press("Enter");
      assert.ok(await ask(page, `visible(${form})`));
    }
    await page.press("Enter", { ctrl: true });
    await until(page, path("/m/1001"));
    assert.equal(api.queued.size, sent + 1);
    assert.ok([...api.queued.values()].at(-1).text.startsWith(words));
  }
});

inBrowser("the focus: in the text of an answer, in To of a new message, and back in the list", "/", { ...wide, ...never }, async (page) => {
  await until(page, loaded);
  await click(page, "Neue Nachricht");
  await until(page, `document.activeElement === ${to}`);
  await page.press("Tab");
  await closeForm(page);
  // Nothing was open, so it is on the list, where no key does anything to a message.
  await until(page, `${path("/")} && document.activeElement.matches("[data-list]")`);
  await ask(page, `${row(1003)}.querySelector("button").click()`);
  await answer(page);
  assert.equal(await ask(page, `${field}.selectionStart`), words.length);
  await closeForm(page);
  await until(page, `${path("/m/1003")} && ${focusedRow} === "1003"`);
});

// --- sending, taking back, discarding ----------------------------------------------------

inBrowser("sending leads back to the message, and taking it back to the same place in the text", "/", { ...wide, ...never }, async (page, api) => {
  await until(page, loaded);
  await ask(page, `${row(1001)}.querySelector("button").click()`);
  await answer(page);
  await click(page, "Senden");
  await until(page, `${path("/m/1001")} && ${notice}.includes("Nachricht gesendet")`);
  assert.equal([...api.queued.values()][0].text.startsWith(words), true);
  await click(page, "Rückgängig");
  await until(page, `${path("/compose/1")} && document.activeElement === ${field} && ${field}.selectionStart === ${words.length}`);
  await page.type("Sorry. ");
  await closeForm(page);
  await until(page, path("/m/1001"));
  assert.ok(api.drafts[0].text.startsWith(`${words}Sorry.`));
  await page.run("history.back()");
  await until(page, path("/"));
});

inBrowser("a message that cannot be sent stays, with the cursor where it was", "/", { ...wide, ...never }, async (page) => {
  await until(page, loaded);
  await click(page, "Neue Nachricht");
  await until(page, `document.activeElement === ${to}`);
  await page.type("nobody");
  await page.press("Enter", { ctrl: true });
  await until(page, "document.querySelector('[data-compose] [role=alert]')?.innerText.length > 5 && !button('Senden').disabled");
  await until(page, `document.activeElement === ${to}`);
  await page.type(" else");
  assert.equal(await ask(page, `${to}.value`), "nobody else");
});

inBrowser("whoever goes on while a message is being sent stays where they are", "/", { ...wide, ...never }, async (page, api) => {
  await until(page, loaded);
  await ask(page, `${row(1001)}.querySelector("button").click()`);
  await answer(page);
  const go = api.slowDown("POST /messages/send");
  await click(page, "Senden");
  await until(page, "button('Wird gesendet') && document.querySelector('[data-compose] [inert]')");
  await ask(page, `${row(1002)}.querySelector("button").click()`);
  await until(page, path("/m/1002"));
  go();
  await until(page, `${notice}.includes("Nachricht gesendet")`);
  assert.equal(await page.run("location.pathname"), "/m/1002");
  assert.equal(api.queued.size, 1);
});

inBrowser("pressing send twice sends once", "/m/1001", { ...wide, ...never }, async (page, api) => {
  await answer(page);
  await ask(page, "(button('Senden').click(), button('Senden').click())");
  await until(page, `${path("/m/1001")} && ${notice}?.includes("Nachricht gesendet")`);
  assert.equal(api.asked.filter((a) => a.startsWith("POST /messages/send")).length, 1);
});

inBrowser("sending later, from the menu next to Send", "/m/1001", { ...wide, ...never }, async (page, api) => {
  await answer(page);
  await click(page, "Anders senden");
  await click(page, "Später senden");
  await until(page, "document.querySelector('dialog[open]')?.innerText.includes('Morgen früh')");
  await click(page, "Morgen früh");
  await until(page, `${path("/m/1001")} && ${notice}.includes("Wird gesendet: Fr")`);
  assert.equal(JSON.parse(api.asked.findLast((a) => a.startsWith("POST /messages/send")).slice(20)).at, "2026-12-25T07:00:00.000Z");
  await click(page, "Rückgängig");
  await until(page, `${path("/compose/1")} && ${field}?.value.startsWith(${JSON.stringify(words)})`);
});

for (const [name, size, open] of [["a computer", wide, ["Verwerfen"]], ["a phone", phone, ["Mehr", "Verwerfen"]]]) {
  inBrowser(`discarding asks once on ${name}, and leads back`, "/m/1001", { ...size, ...never }, async (page, api) => {
    await answer(page);
    const start = async () => {
      for (const b of open) {
        await click(page, b);
      }
      await until(page, "document.querySelector('dialog[open]')?.innerText.includes('Entwurf verwerfen?')");
    };
    await start();
    await page.press("Escape");
    await until(page, "!document.querySelector('dialog[open]')");
    assert.ok(await ask(page, `${field}.value.startsWith(${JSON.stringify(words)})`));
    await start();
    await ask(page, "[...document.querySelectorAll('dialog[open] button')].find((b) => b.innerText === 'Verwerfen').click()");
    await until(page, path("/m/1001"));
    assert.equal(api.drafts.length, 0);
    assert.equal(await ask(page, `${notice} ?? ""`), ""); // no draft to go on with
    // Its address is still ahead in the history.
    await page.run("history.forward()");
    await until(page, "document.querySelector('[data-compose] [role=alert]')?.innerText.includes('gibt es nicht mehr')");
    await click(page, "Zurück");
    await until(page, path("/m/1001"));
  });
}

inBrowser("an answer without a word leaves no draft and says nothing", "/m/1001", { ...wide, ...never }, async (page, api) => {
  await answer(page, { type: "" });
  await ask(page, `${row(1002)}.querySelector("button").click()`);
  await until(page, path("/m/1002"));
  await happens(() => api.asked.includes("POST /drafts/1/closed"));
  assert.equal(await ask(page, `${notice} ?? ""`), "");
  assert.equal(api.asked.some((a) => a.startsWith("PUT /drafts/1")), false);
});

inBrowser("the notice of a draft does not take the place of the one for taking back", "/m/1001", { ...wide, ...never }, async (page, api) => {
  await answer(page);
  await click(page, "Senden");
  await until(page, `${path("/m/1001")} && ${notice}?.includes("Nachricht gesendet")`);
  await answer(page);
  await ask(page, `${row(1002)}.querySelector("button").click()`);
  await until(page, path("/m/1002"));
  await stored(page, api, 2);
  assert.ok(await ask(page, `${notice}.includes("Nachricht gesendet")`));
});

// --- other windows and programs --------------------------------------------------------

const says = (text) => `document.querySelector('[data-compose] form')?.innerText.includes(${JSON.stringify(text)})`;

inBrowser("a draft that is sent in another window while it is open", "/m/1001", { ...wide, ...never }, async (page, api) => {
  api.drafts.push(draft());
  await until(page, "button('Antworten')");
  await visit(page, "/compose/7");
  await until(page, `visible(${field}) && folders().innerText.includes('2 Entwürfe')`);
  const sent = api.remove(7);
  await until(page, says("in einem anderen Fenster gesendet oder verworfen"));
  assert.equal(await ask(page, "button('Senden').disabled"), true);
  assert.equal(await ask(page, "!!button('Als neuen Entwurf behalten')"), false); // nothing is only here
  // It is taken back there.
  api.putBack(sent);
  await until(page, `!${says("in einem anderen Fenster")} && !button('Senden').disabled`);
  api.remove(7);
  await until(page, says("in einem anderen Fenster"));
  await ask(page, `(${field}.focus(), ${field}.setSelectionRange(0, 0))`);
  await page.type(words);
  await until(page, "button('Als neuen Entwurf behalten')");
  // What was written since then holds the form.
  await ask(page, "document.querySelector('li[data-message=\"1002\"] button').click()");
  await until(page, "document.querySelector('[data-compose] [role=alert]')?.innerText.includes('steht nur noch hier')");
  assert.equal(await page.run("location.pathname"), "/compose/7");
  // If that fails, the form still stays.
  api.setDown(true);
  await click(page, "Als neuen Entwurf behalten");
  await until(page, says("Der Scrinium-Server ist nicht erreichbar"));
  await ask(page, "document.querySelector('li[data-message=\"1002\"] button').click()");
  await until(page, "document.querySelector('[data-compose] [role=alert]')?.innerText.includes('steht nur noch hier')");
  assert.equal(await page.run("location.pathname"), "/compose/7");
  api.setDown(false);
  await click(page, "Als neuen Entwurf behalten");
  await until(page, `${path("/compose/8")} && ${field}?.value.startsWith(${JSON.stringify(words)})`);
  assert.deepEqual(api.drafts.map((d) => [d.id, d.to, d.subject]), [[8, draft().to, "Potato salad"]]);
  assert.deepEqual(page.questions(), []);
});

inBrowser("storing a draft that was discarded elsewhere finds that out", "/", { ...wide, ...atOnce }, async (page, api) => {
  await until(page, loaded);
  api.drafts.push(draft());
  await visit(page, "/compose/7");
  await until(page, `visible(${field})`);
  api.drafts.splice(0); // and nobody has said so
  await ask(page, `${field}.focus()`);
  await page.type(words);
  await until(page, "button('Als neuen Entwurf behalten')");
  await click(page, "Verwerfen");
  await ask(page, "[...document.querySelectorAll('dialog[open] button')].find((b) => b.innerText === 'Verwerfen').click()");
  await until(page, path("/"));
});

inBrowser("a draft that another program changes while it is open", "/", { ...wide, ...never }, async (page, api) => {
  await until(page, loaded);
  api.drafts.push(draft());
  await visit(page, "/compose/7");
  await until(page, `visible(${field})`);
  api.changeElsewhere(7, { text: "From the phone" });
  await until(page, says("in einem anderen Programm geändert. Wenn du hier weiterschreibst"));
  await click(page, "Die andere Fassung zeigen");
  await until(page, `${path("/compose/8")} && ${field}?.value === "From the phone"`);
  await until(page, says("Du siehst diese Fassung"));

  // Whoever has written here has two drafts then.
  api.changeElsewhere(8, { text: "From the phone again" });
  await until(page, says("Wenn du hier weiterschreibst"));
  await ask(page, `${field}.focus()`);
  await page.type(words);
  await click(page, "Die andere Fassung zeigen");
  await until(page, `${path("/compose/9")} && ${field}?.value === "From the phone again"`);
  await stored(page, api, 8);
  await closeForm(page);
  await until(page, path("/"));
});

inBrowser("the notices of a draft are above its fields", "/", { ...wide, ...never }, async (page, api) => {
  await until(page, loaded);
  api.drafts.push(draft({ notice: "notOnServer" }), draft({ id: 8, notice: "copyRefused" }));
  for (const [id, text] of [[7, "nicht mehr auf dem Mailserver"], [8, "keine Kopie dieses Entwurfs angenommen"]]) {
    await visit(page, `/compose/${id}`);
    await until(page, says(text));
    assert.ok(await ask(page, `[...document.querySelectorAll('[data-compose] [role=status]')].find((s) => s.innerText.includes(${JSON.stringify(text)})).getBoundingClientRect().bottom <= ${to}.getBoundingClientRect().top`));
  }
});

inBrowser("going on with a draft of another program", "/drafts", { ...wide, ...never }, async (page, api) => {
  await until(page, "all('main li button').length === 1");
  await ask(page, "all('main li button')[0].click()");
  await until(page, `${path("/drafts/compose/1")} && visible(${field})`);
  assert.ok(api.asked.some((a) => a.startsWith('POST /drafts {"mode":"continue"')));
});

// --- the fields --------------------------------------------------------------------------

inBrowser("suggestions for recipients, with the keyboard and the mouse", "/", { ...wide, ...never }, async (page) => {
  await until(page, loaded);
  await click(page, "Neue Nachricht");
  await until(page, `document.activeElement === ${to}`);
  const options = "document.querySelectorAll('[role=option]')";
  await page.type("ben");
  await until(page, `${options}.length > 0`);
  await page.press("Enter");
  await until(page, `${to}.value.includes("@") && ${options}.length === 0`);
  assert.match(await ask(page, `${to}.value`), /Bennett <.+@.+>, $/);
  await page.type("web");
  await until(page, `${options}.length > 0`);
  assert.ok(await ask(page, `${options}[0].getBoundingClientRect().height >= 44`));
  await press(page, `${options}[0]`);
  await until(page, `(${to}.value.match(/@/g) ?? []).length === 2 && document.activeElement === ${to}`);
  await click(page, "Cc, Bcc");
  assert.equal(await ask(page, "all('[data-compose] input[role=combobox]').length"), 3);
});

inBrowser("the sender: its dot, its signature, and only a line if there is one", "/", { ...wide, ...never }, async (page, api) => {
  await until(page, loaded);
  api.drafts.push(draft({ text: "Hello\n\n-- \nRobin Taylor\n4 Linden Street, 12345 Springfield" }));
  const signature = api.accounts[0].mail.senders[0].signature;
  api.drafts[0].text = `Hello\n\n-- \n${signature}`;
  await visit(page, "/compose/7");
  const from = "document.querySelector('[data-compose] select[aria-label=Von]')";
  await until(page, `visible(${from}) && ${from}.options.length === 4`);
  const dot = `getComputedStyle(${from}.previousElementSibling).backgroundColor`;
  const before = await ask(page, dot);
  await ask(page, `(() => { Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, "value").set.call(${from}, "20"); ${from}.dispatchEvent(new Event("change", { bubbles: true })); })()`);
  await until(page, `${dot} !== ${JSON.stringify(before)}`);
  assert.equal(await ask(page, `${field}.value.includes(${JSON.stringify(signature.split("\n")[0])})`), false);
  await closeForm(page);
  await happens(() => api.drafts[0].senderId === 20 && api.drafts[0].accountId === 2);
});
inBrowser("one address is a line of text", "/", { ...wide, ...never }, async (page) => {
  await until(page, loaded);
  await click(page, "Neue Nachricht");
  await until(page, `document.activeElement === ${to}`);
  assert.equal(await ask(page, "document.querySelectorAll('[data-compose] select').length"), 0);
  assert.ok(await ask(page, "document.querySelector('[data-compose] form').innerText.includes('Robin Taylor <')"));
}, { paused: [1, 3] });

inBrowser("formatting on and off, and what it asks", "/m/1001", { ...wide, ...never }, async (page, api) => {
  await answer(page);
  assert.equal(await ask(page, "!!button('Fett')"), false);
  await click(page, "Formatierung");
  await until(page, `${editor}?.innerText.startsWith(${JSON.stringify(words)}) && button('Fett')`);
  // The buttons stay in view while a long text scrolls.
  assert.equal(await ask(page, "button('Fett').closest('.overflow-y-auto')"), null);
  await ask(page, `(${editor}.focus(), getSelection().setBaseAndExtent(${editor}.firstChild.firstChild, 0, ${editor}.firstChild.firstChild, 4))`);
  await press(page, "button('Fett')");
  await until(page, `${editor}.querySelector("strong")?.innerText === "This" && button('Fett').ariaPressed === "true"`);
  await press(page, "button('Link')");
  await until(page, "document.activeElement.ariaLabel === 'Adresse des Links'");
  await page.type("example.org");
  await page.press("Enter");
  await until(page, `${editor}.querySelector("a")?.href === "https://example.org/" && document.activeElement === ${editor}`);
  assert.ok(await ask(page, `visible(${form})`)); // Enter there does not send
  await click(page, "Formatierung");
  await until(page, "document.querySelector('dialog[open]')");
  await ask(page, "[...document.querySelectorAll('dialog[open] button')].find((b) => b.innerText === 'Formatierung entfernen').click()");
  await until(page, `${field}?.value.startsWith(${JSON.stringify(words)})`);
  await closeForm(page);
  await until(page, path("/m/1001"));
  assert.equal(api.drafts[0].rich, null);
});

inBrowser("formatted text is taken back with the cursor in its place", "/m/1001", { ...wide, ...never }, async (page) => {
  await until(page, "button('Antworten') && !button('Antworten').disabled");
  await click(page, "Antworten");
  await until(page, `document.activeElement === ${editor}`);
  await page.type(words);
  await until(page, `${editor}.innerText.startsWith(${JSON.stringify(words)})`);
  await page.press("Enter", { ctrl: true });
  await until(page, path("/m/1001"));
  await click(page, "Rückgängig");
  await until(page, `document.activeElement === ${editor}`);
  await page.type("!");
  await until(page, `${editor}.innerText.startsWith(${JSON.stringify(`${words}!`)})`);
}, { formatting: true });

for (const formatting of [true, false]) {
  const box = formatting ? editor : field;
  const begins = (text) => `(${box}.value ?? ${box}.innerText).startsWith(${JSON.stringify(text)})`;
  inBrowser(`what comes back has the text also if the browser still has the draft as it was opened, ${formatting ? "formatted" : "plain"}`, "/m/1001", { ...wide, ...never }, async (page, api) => {
    await until(page, "button('Antworten') && !button('Antworten').disabled");
    await click(page, "Antworten");
    await until(page, `document.activeElement === ${box}`);
    // On a busy computer, it is there for longer.
    await page.run("import('/src/session.ts').then(({ queryClient }) => { queryClient.getQueryCache().find({ queryKey: ['draft', 1] }).gcTime = 1e8; })");
    await page.type(words);
    await until(page, begins(words));
    await page.press("Enter", { ctrl: true });
    await until(page, path("/m/1001"));
    await click(page, "Rückgängig");
    await until(page, `document.activeElement === ${box}`);
    await page.type("!");
    await until(page, begins(`${words}!`));
    await closeForm(page);
    await happens(() => JSON.stringify(api.drafts.find((d) => d.id === 1)).includes(`${words}!`));
  }, { formatting });
}

// --- phones ------------------------------------------------------------------------------

// There is no keyboard in a test, so the page is told that one covers it, as in Safari.
const keyboard = `{
  const view = Object.assign(new EventTarget(), { height: 0, offsetTop: 0, scale: 1, width: 390 });
  Object.defineProperty(window, "visualViewport", { value: view });
  addEventListener("DOMContentLoaded", () => { view.height = innerHeight; });
  window.keyboard = (high) => { view.height = innerHeight - high; view.dispatchEvent(new Event("resize")); };
}`;
for (const formatting of [false, true]) {
  inBrowser(`the line with the cursor stays above the keyboard of a phone, ${formatting ? "formatted" : "plain"}`, "/", { ...phone, before: keyboard + never.before }, async (page, api) => {
    await until(page, loaded);
    const lines = Array.from({ length: 60 }, (_, i) => `Line ${i + 1}`);
    api.drafts.push(draft({ text: lines.join("\n"), rich: formatting ? lines.map((text) => ({ kind: "text", spans: [{ text }] })) : null }));
    await visit(page, "/compose/7");
    const text = formatting ? editor : field;
    await until(page, `visible(${text})`);
    // At the end of the text, where the keyboard will be.
    await ask(page, formatting ? `(${editor}.focus(), getSelection().collapse(${editor}.lastChild.firstChild, 7))` : `(${field}.focus(), ${field}.setSelectionRange(1e6, 1e6))`);
    await page.run("keyboard(336)");
    const bar = "Math.round(document.querySelector('[data-tools]').getBoundingClientRect().bottom)";
    await until(page, `${bar} === 508`);
    const caret = formatting
      ? "(() => { const r = document.createRange(); r.selectNodeContents(getSelection().focusNode.nodeType === 3 ? getSelection().focusNode.parentNode : getSelection().focusNode); return r.getBoundingClientRect().bottom; })()"
      : `(() => { const copy = ${field}.previousElementSibling.firstChild; const r = document.createRange(); r.setStart(copy, ${field}.selectionEnd); r.setEnd(copy, ${field}.selectionEnd + 1); return r.getBoundingClientRect().bottom; })()`;
    const seen = `(() => { const b = ${caret}; return b > 61 && b <= document.querySelector('[data-tools]').getBoundingClientRect().top; })()`;
    await until(page, seen);
    for (let i = 0; i < 4; i++) {
      await page.press("Enter");
      await page.type("more");
      assert.equal(await ask(page, seen), true, `line ${i}`);
    }
    // The bar on top stays, too, so that it can be sent.
    assert.ok(await ask(page, "button('Senden').getBoundingClientRect().top >= 0 && button('Senden').getBoundingClientRect().bottom < 62"));
    await page.run("keyboard(0)");
    await until(page, `${bar} === 844`);
  });
}

inBrowser("what is under More on a phone", "/m/1001", { ...phone, ...never }, async (page) => {
  await answer(page);
  await click(page, "Mehr");
  const items = "[...document.querySelectorAll('[role=menuitem]')].map((i) => i.innerText.trim())";
  assert.deepEqual(await ask(page, items), ["Später senden …", "Erinnern, wenn niemand antwortet …", "Text formatieren", "Vorlage einfügen", "Als Vorlage speichern", "Verwerfen"]);
  await click(page, "Text formatieren");
  await until(page, `${editor} && button('Fett')`);
  assert.ok(await ask(page, "button('Fett').closest('[data-tools]') !== null"));
  await click(page, "Mehr");
  assert.deepEqual(await ask(page, items), ["Später senden …", "Erinnern, wenn niemand antwortet …", "Formatierung entfernen", "Vorlage einfügen", "Als Vorlage speichern", "Verwerfen"]);
});

for (const [name, size, least] of [["computers", wide, 44], ["phones", phone, 48], ["narrow computers", { width: 768 }, 44]]) {
  inBrowser(`every target of the form is large enough on ${name}`, "/m/1001", { ...size, ...never }, async (page) => {
    await until(page, "button('Antworten') && !button('Antworten').disabled");
    await click(page, "Antworten");
    await until(page, `document.activeElement === ${editor}`);
    await choose(page, ["Recipe.pdf"]);
    await until(page, "button('Recipe.pdf entfernen')");
    const small = tooSmall(least).replace('all("button, a[href], select")', `[...document.querySelectorAll("[data-compose] :is(button, select, input)")].filter(visible).filter((b) => !b.closest("[data-tools]") || b.getBoundingClientRect().right < innerWidth)`);
    assert.deepEqual(await ask(page, small), []);
  }, { formatting: true });
}
});
