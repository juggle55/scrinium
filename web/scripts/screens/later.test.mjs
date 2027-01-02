// Putting mail away until later, and waiting for an answer. screens.test.mjs runs them, in the same process.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, happens, inBrowser, phone, time, tooSmall, until, wide } from "../browser.mjs";

const listed = "all('[data-list] li[data-message]').length > 0";
const notice = "(document.querySelector('body [role=status].fixed')?.innerText ?? '')";
const dialog = "document.querySelector('dialog[open]')";
const presets = `[...${dialog}.querySelectorAll("button")].map((b) => b.innerText.split("\\n")[0])`;
const line = "all('main [data-later]').map((l) => l.innerText).join('|')";
const row = (id) => `document.querySelector('li[data-later="${id}"]')`;
const rows = "all('li[data-later]').map((l) => Number(l.dataset.later))";
const item = (name) => `[...document.querySelectorAll('[role=menuitem]')].find((i) => i.innerText.startsWith("${name}"))`;
const inRow = async (page, id, name) => {
  const button = `[...(${row(id)}?.querySelectorAll("button") ?? [])].find((b) => b.innerText.startsWith("${name}"))`;
  await until(page, `${button} && !${button}.disabled`);
  await ask(page, `${button}.click()`);
};
/** Folders have such a menu, too. */
const more = async (page) => {
  const button = "document.querySelector('main [aria-label=Mehr]:not(:disabled)')";
  await until(page, button);
  await ask(page, `${button}.click()`);
};
const menu = async (page, name) => {
  await more(page);
  await until(page, item(name));
  await ask(page, `${item(name)}.click()`);
};
/** What the browser has sent, without the path. */
const sent = (api, start) => api.asked.filter((a) => a.startsWith(`${start} {`)).map((a) => JSON.parse(a.slice(start.length + 1)));
const go = async (page, path) => page.goto(`${await page.run("location.origin")}${path}`);
const L = { later: true };
const open = async (page) => {
  await until(page, listed);
  await page.press("j");
  await until(page, "location.pathname.includes('/m/') && button('Antworten') && !button('Antworten').disabled");
};

describe("later", { concurrency: 4 }, () => {
inBrowser("z puts the open message away, and that can be undone", "/", wide, async (page, api) => {
  await open(page);
  assert.equal(await ask(page, "location.pathname"), "/m/1001");
  await page.press("z");
  await until(page, dialog);
  assert.deepEqual((await ask(page, presets)).slice(0, 4), ["Heute Abend", "Morgen", "Am Wochenende", "Nächste Woche"]);
  await page.press("Enter"); // the first one has the focus
  await until(page, `${time(notice)}.includes("Nachricht weggelegt bis Do. 24. Dez., 18:00")`);
  assert.deepEqual(sent(api, "POST /later"), [{ ids: [1001], at: "2026-12-24T17:00:00.000Z" }]);
  // The next one opens, and the column says that there is something.
  await until(page, "location.pathname === '/m/1002' && !all('[data-message=\"1001\"]').length");
  await until(page, "folders().querySelector('section').innerText.includes('Später')");
  await click(page, "Rückgängig");
  await until(page, "all('[data-message=\"1001\"]').length === 1");
  assert.deepEqual(sent(api, "POST /messages/actions").at(-1), { ids: [1001], action: "move", mailboxId: 100 });
  await until(page, "!folders().querySelector('section').innerText.includes('Später')");
});

inBrowser("the button, and a time of one's own", "/", wide, async (page, api) => {
  await open(page);
  await click(page, "Für später weglegen");
  await until(page, dialog);
  await ask(page, `(() => { const f = ${dialog}.querySelector("input"); Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(f, "2026-12-24T08:00"); f.dispatchEvent(new Event("input", { bubbles: true })); })()`);
  await click(page, "Bis dahin weglegen"); // that is over
  assert.ok(await ask(page, `!!${dialog}`));
  await ask(page, `(() => { const f = ${dialog}.querySelector("input"); Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(f, "2027-01-04T07:30"); f.dispatchEvent(new Event("input", { bubbles: true })); })()`);
  await click(page, "Bis dahin weglegen");
  await until(page, `${time(notice)}.includes("Mo. 4. Jan., 07:30")`);
  assert.deepEqual(sent(api, "POST /later"), [{ ids: [1001], at: "2027-01-04T06:30:00.000Z" }]);
});

inBrowser("a conversation goes as a whole, and is one line", "/mailbox/200", wide, async (page, api) => {
  await until(page, "all('[data-message=\"1139\"]').length === 1");
  await ask(page, "document.querySelector('[data-message=\"1139\"] button').click()");
  await until(page, "button('Archivieren')");
  await page.press("z");
  await until(page, dialog);
  await click(page, "Morgen");
  await until(page, `${notice}.includes("2 Nachrichten weggelegt")`);
  assert.deepEqual(sent(api, "POST /later")[0].ids.sort(), [1137, 1139]);
  await go(page, "/later");
  await until(page, `${rows}.join() === "1139"`);
  assert.match(await ask(page, `${row(1139)}.innerText`), /2 Nachrichten/);
  await inRow(page, 1139, "Jetzt zurückholen");
  await until(page, "document.body.innerText.includes('Nichts ist weggelegt')");
  // The list shows it before the server has heard of it.
  await happens(() => sent(api, "POST /messages/actions").length > 0);
  assert.deepEqual(sent(api, "POST /messages/actions").at(-1).ids.sort(), [1137, 1139]);
});

for (const [name, size] of Object.entries({ phones: phone, computers: wide })) {
  inBrowser(`the list on ${name}`, "/later", size, async (page) => {
    await until(page, `${rows}.length === 5`);
    // Soonest first, then what waits, then what has no time.
    assert.deepEqual(await ask(page, rows), [1002, 1006, 1129, 1130, 1132]);
    assert.deepEqual(await ask(page, "all('main h2').map((h) => h.innerText)"), ["Weggelegt", "Warten auf Antwort", "Ohne Zeit"]);
    assert.equal(await ask(page, "heading()"), "Später");
    assert.match(await ask(page, time(`${row(1002)}.innerText`)), /Kommt Fr. 25. Dez., 08:00 zurück/);
    assert.match(await ask(page, `${row(1129)}.innerText`), /Noch hat niemand geantwortet/);
    assert.match(await ask(page, time(`${row(1130)}.innerText`)), /wirst du So. 27. Dez., 08:00 erinnert/);
    assert.ok(await ask(page, "document.documentElement.scrollWidth <= innerWidth"));
    assert.deepEqual(await ask(page, tooSmall(size === phone ? 48 : 44)), []);
  }, { ...L, long: true });
}

inBrowser("the list changes a time, and has the way back", "/later", wide, async (page, api) => {
  await until(page, row(1002));
  await inRow(page, 1002, "Andere Zeit");
  await until(page, dialog);
  await click(page, "Nächste Woche");
  await until(page, `${time(notice)}.includes("Die Nachricht kommt Mo. 28. Dez., 08:00 zurück")`);
  assert.deepEqual(sent(api, "POST /later"), [{ ids: [1002], at: "2026-12-28T07:00:00.000Z" }]);
  // By now both come back at the same time, and the newer one is above.
  await until(page, `${time(`${row(1002)}.innerText`)}.includes("Mo. 28. Dez.")`);
  await inRow(page, 1132, "Zeit wählen");
  await until(page, dialog);
  await click(page, "Morgen");
  await until(page, `${rows}[0] === 1132 && !document.body.innerText.includes("Ohne Zeit")`);
  await ask(page, `${row(1006)}.querySelector("button").click()`);
  await until(page, "location.pathname === '/mailbox/170/m/1006'");
  await until(page, `${time(line)}.includes("Kommt Mo. 28. Dez., 08:00 zurück")`);
  await until(page, `${time("document.querySelector('[data-message=\"1006\"] time')?.innerText")}.includes("Mo. 28. Dez., 08:00")`);
  await page.press("Escape");
  await until(page, "location.pathname === '/later'");
}, L);

inBrowser("following up, another time, and no more waiting", "/later", wide, async (page, api) => {
  await until(page, row(1129));
  await inRow(page, 1130, "Andere Zeit");
  await until(page, dialog);
  assert.deepEqual((await ask(page, presets)).slice(0, 2), ["Nach 3 Tagen", "Nach einer Woche"]);
  await click(page, "Nach einer Woche");
  await until(page, `${time(notice)}.includes("Scrinium erinnert dich Do. 31. Dez.")`);
  assert.match(sent(api, "PUT /messages/1130/await")[0].at, /^2026-12-31T08:0/);
  await inRow(page, 1130, "Nicht mehr warten");
  await until(page, `!${row(1130)}`);
  assert.ok(api.asked.includes("DELETE /messages/1130/await"));
  await inRow(page, 1129, "Nachfassen");
  await until(page, "location.pathname === '/later/compose/1'");
  const { mode, messageId } = sent(api, "POST /drafts")[0];
  assert.deepEqual([mode, messageId], ["replyAll", 1129]);
}, L);

inBrowser("waiting for an answer to a message that was sent", "/all/sent/1", wide, async (page, api) => {
  await open(page);
  await menu(page, "Erinnern, wenn niemand antwortet");
  await until(page, dialog);
  await click(page, "Nach 3 Tagen");
  await until(page, `${time(line)}.includes("wirst du So. 27. Dez.")`);
  assert.equal(sent(api, "PUT /messages/1129/await").length, 1);
  await more(page);
  await until(page, "all('[role=menuitem]').length > 0");
  assert.equal(await ask(page, `!!${item("Erinnern")}`), false);
  await page.press("Escape");
  await click(page, "Nicht mehr warten");
  await until(page, `${line} === ""`);
});

inBrowser("who has an answer already is told so, and mail of others has no such thing", "/mailbox/202/m/1138", wide, async (page) => {
  await until(page, "button('Archivieren') && !button('Archivieren').disabled");
  await until(page, "document.querySelector('[data-item=\"1138\"]')");
  await menu(page, "Erinnern, wenn niemand antwortet");
  await until(page, dialog);
  await click(page, "Nach 3 Tagen");
  await until(page, `${notice}.includes("geantwortet")`);
  await go(page, "/m/1001");
  await until(page, "button('Archivieren') && !button('Archivieren').disabled && document.querySelector('[data-item] header')");
  await more(page);
  await until(page, item("Für später weglegen"));
  assert.equal(await ask(page, `!!${item("Erinnern")}`), false);
});

inBrowser("only what is one's own can be put away", "/mailbox/800", wide, async (page) => {
  await open(page);
  assert.equal(await ask(page, "!!button('Für später weglegen')"), false);
  await page.press("z");
  await until(page, `${notice}.includes("Weglegen kannst du nur deine eigenen")`);
  await go(page, "/all/trash");
  await open(page);
  assert.equal(await ask(page, "!!button('Für später weglegen')"), false);
  await go(page, "/mailbox/200");
  await open(page);
  await page.press("z");
  await until(page, `${notice}.includes("nur zum Lesen da")`);
  assert.equal(await ask(page, `!!${dialog}`), false);
}, { sharedMail: true, readOnly: [2] });

inBrowser("on phones, the menu puts away", "/", phone, async (page, api) => {
  await until(page, listed);
  await ask(page, "document.querySelector('[data-message=\"1001\"] button').click()");
  await until(page, "button('Archivieren') && !button('Archivieren').disabled");
  await menu(page, "Für später weglegen");
  await until(page, dialog);
  assert.ok(await ask(page, `${dialog}.getBoundingClientRect().height < innerHeight`));
  await click(page, "Morgen");
  await until(page, `${time(notice)}.includes("weggelegt bis Fr. 25. Dez., 08:00")`);
  assert.equal(sent(api, "POST /later").length, 1);
});

inBrowser("selected messages, and what could not be put away comes back", "/", wide, async (page, api) => {
  await until(page, listed);
  await ask(page, "document.querySelectorAll('[data-message] input').forEach((b, i) => i < 2 && b.click())");
  await page.press("z");
  await until(page, dialog);
  await click(page, "Morgen");
  await until(page, `${notice}.includes("2 Nachrichten nicht geändert")`);
  assert.equal(sent(api, "POST /later")[0].ids.length, 2);
  await until(page, "all('[data-message=\"1001\"]').length === 1");
}, { failing: ["POST /later"] });

inBrowser("the folder for later can be renamed, and shows that name", "/mailbox/170", wide, async (page) => {
  await until(page, "all('[data-list] li[data-message]').length === 2");
  assert.equal(await ask(page, "heading()"), "Später");
  const button = "folders().querySelector('[aria-label*=\"Später\"][aria-haspopup=menu]')";
  await until(page, button);
  await ask(page, `${button}.click()`);
  await until(page, "all('[role=menuitem]').length > 0");
  assert.deepEqual(await ask(page, "all('[role=menuitem]').map((i) => i.innerText.trim())"), ["Alles als gelesen", "Name oder Ort ändern"]);
  await ask(page, "all('[role=menuitem]')[1].click()");
  await until(page, `${dialog}?.querySelector("input")`);
  await ask(page, `(${dialog}.querySelector("input").focus(), ${dialog}.querySelector("input").select())`);
  await page.type("Snoozed");
  await page.press("Enter");
  await until(page, "heading() === 'Snoozed'");
}, L);

inBrowser("a reminder while writing is stored with the draft", "/", wide, async (page, api) => {
  await until(page, listed);
  await page.press("c");
  await until(page, "button('Weitere Arten zu senden') || button('Senden')");
  await ask(page, "document.querySelector('[data-compose] [aria-haspopup=menu]').click()");
  await until(page, item("Erinnern, wenn niemand antwortet"));
  await ask(page, `${item("Erinnern, wenn niemand antwortet")}.click()`);
  await until(page, dialog);
  await click(page, "Nach einer Woche");
  await until(page, "document.querySelector('[data-remind]')?.innerText.includes('eine Woche nach dem Senden')");
  await until(page, "document.querySelector('[data-state]').dataset.state === 'saved'");
  assert.deepEqual(sent(api, "PUT /drafts/1").at(-1).remind, { afterSeconds: 604800 });
  // It is still there when the draft is opened again.
  await page.goto(await page.run("location.href"));
  await until(page, "document.querySelector('[data-remind]')");
  await click(page, "Keine Erinnerung");
  await until(page, "!document.querySelector('[data-remind]')");
  await until(page, "document.querySelector('[data-state]').dataset.state === 'saved'");
  assert.equal(sent(api, "PUT /drafts/1").at(-1).remind, undefined);
});
});
