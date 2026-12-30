// Tags of messages in a real browser, with a made-up API. See browser.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, carry, click, drawer, happens, inBrowser, letGo, phone, pickUp, tooSmall, until, wide } from "../browser.mjs";
import { at, dialog, field, pick, sent, type } from "../settings.mjs";
import { notice } from "../writing.mjs";

const rows = "document.querySelectorAll('[data-list] li[data-message]').length > 3";
const message = (id) => `document.querySelector('[data-list] li[data-message="${id}"]')`;
const labels = (id) => `[...${message(id)}.querySelectorAll("[data-tag]")].map((x) => x.dataset.tag).join()`;
const first = (page, n) => ask(page, `all("[data-list] li[data-message]").slice(0, ${n}).map((li) => Number(li.dataset.message))`);
const actions = (api) => sent(api, "POST /messages/actions");
const box = (name) => `[...${dialog}.querySelectorAll("label")].find((l) => l.innerText.trim() === "${name}")?.querySelector("input")`;
const part = `[...(${drawer} ?? document).querySelectorAll("nav section")].find((s) => s.ariaLabel === "Schlagwörter")`;
const row = (name) => `[...${part}.querySelectorAll("span[title]")].find((s) => s.title === "${name}")?.closest(".group\\\\/row")`;
const tags = [{ name: "Steuer", color: "#b5473a", keyword: "steuer" }, { name: "Büro", color: "#3f6e9e", keyword: "b&apw-ro" }, { name: "Reise", color: "#4e7a4a", keyword: "reise" }];
const some = { tags, keywords: { 1002: ["steuer", "holiday"], 1005: ["b&apw-ro", "reise", "steuer"] } };

describe("tags", { concurrency: 4 }, () => {
for (const [size, dark] of [[wide, false], [phone, true]]) {
  inBrowser(`a list shows two of them, and the open message all, at ${size.width} px`, "/mailbox/100", { ...size, dark }, async (page) => {
    await until(page, `${rows} && ${message(1002)}`);
    const with3 = await ask(page, "[...document.querySelectorAll('li[data-message]')].find((li) => li.querySelectorAll('[data-tag]').length === 2)?.dataset.message");
    assert.equal(await ask(page, labels(1002)), "Steuer"); // the other keyword has no tag
    assert.equal(await ask(page, "document.documentElement.scrollWidth <= innerWidth"), true);
    // Nothing of the row is cut off.
    assert.equal(await ask(page, `${message(1002)}.querySelector("button").scrollWidth <= ${message(1002)}.querySelector("button").clientWidth`), true);
    if (with3) {
      assert.match(await ask(page, `${message(with3)}.innerText`), /\+1/);
    }
    await ask(page, `${message(1002)}.querySelector("button").click()`);
    await until(page, `document.querySelector("[data-tags]")?.innerText === "Steuer"`);
    assert.deepEqual((await ask(page, tooSmall(44))).filter((s) => /Schlagw/.test(s)), []);
  }, some);
}

inBrowser("the key opens the dialog, and each click counts at once", "/mailbox/100", wide, async (page, api) => {
  await until(page, rows);
  const [one, two] = await first(page, 2);
  for (const id of [one, two]) {
    await ask(page, `${message(id)}.querySelector("input").click()`);
  }
  await ask(page, "document.activeElement.blur()");
  await page.press("t");
  await until(page, `${dialog}?.innerText.includes("Schlagwörter von 2 Nachrichten")`);
  const steuer = await ask(page, `[${box("Steuer")}.checked, ${box("Steuer")}.indeterminate, ${box("Reise")}.checked, ${box("Reise")}.indeterminate]`);
  assert.deepEqual(steuer, [false, true, false, false]); // only one of the two has it
  await ask(page, `${box("Reise")}.click()`);
  await until(page, `${labels(one)}.includes("Reise") && ${labels(two)}.includes("Reise") && ${box("Reise")}.checked`);
  await ask(page, `${box("Steuer")}.click()`);
  await until(page, `${labels(one)}.includes("Steuer") && ${labels(two)}.includes("Steuer")`);
  await ask(page, `${box("Reise")}.click()`);
  await until(page, `!${labels(one)}.includes("Reise") && !${labels(two)}.includes("Reise")`);
  await happens(() => actions(api).length === 3);
  const without = [one, two].filter((id) => id !== 1002);
  assert.deepEqual(actions(api).map((a) => [a.ids, a.action, a.tagId]), [[[one, two], "tag", 3], [without, "tag", 1], [[one, two], "untag", 3]]);
  // A new one is on the messages right away.
  await ask(page, `${dialog}.querySelector("input[aria-label='Neues Schlagwort']").focus()`);
  await page.type("Garten");
  await page.press("Enter");
  await until(page, `${box("Garten")}?.checked && ${labels(one)}.includes("Garten")`);
  assert.equal(sent(api, "POST /tags")[0].name, "Garten");
  await page.press("Escape");
  await until(page, `!${dialog} && ${row("Garten")}`);
}, some);

inBrowser("a server that keeps no tags says so, and nothing seems to have one", "/mailbox/100", wide, async (page) => {
  await until(page, rows);
  const [one] = await first(page, 1);
  await ask(page, `${message(one)}.querySelector("button").click()`);
  await until(page, `${at(`/mailbox/100/m/${one}`)} && !button("Antworten")?.disabled`);
  await page.press("t");
  await until(page, box("Reise"));
  await ask(page, `${box("Reise")}.click()`);
  await until(page, `${notice}?.includes("behält in diesem Ordner keine Schlagwörter") && !${labels(one)}.includes("Reise")`);
}, { ...some, noKeywords: [1] });

inBrowser("the menu lists the messages of a tag from all accounts, with filters", "/", { ...wide, height: 1100 }, async (page, api) => {
  await until(page, `${rows} && ${row("Steuer")}`);
  const [mine, other] = await ask(page, "fetch('/api/v1/views/inbox?limit=20').then((r) => r.json()).then((p) => [1, 2].map((a) => p.messages.find((m) => m.accountId === a).id))");
  for (const id of [mine, other]) {
    await pickUp(page, message(id));
    await carry(page, row("Reise"));
    await until(page, `all('[data-over]').length === 1`);
    await letGo(page, row("Reise"));
    await until(page, `${notice}?.includes("Nachricht hat jetzt das Schlagwort „Reise“") && ${labels(id)}.includes("Reise")`);
  }
  await ask(page, `${row("Reise")}.querySelector("button").click()`);
  await until(page, `${at("/tag/3")} && heading() === "Reise" && ${message(mine)} && ${message(other)} && current(folders()) === "Reise"`);
  await click(page, "Ungelesen");
  await happens(() => sent(api, "POST /search").length > 0);
  assert.equal(sent(api, "POST /search").at(-1).query, 'tag:"Reise" is:unread');
  await click(page, "Alle");
  await until(page, message(other));
  await ask(page, `${message(other)}.querySelector("button").click()`);
  await until(page, at(`/tag/3/m/${other}`));
  // What was dropped can be taken back.
  assert.equal(actions(api).filter((a) => a.action === "tag").length, 2);
  await page.reload();
  await until(page, `heading() !== "" && ${message(mine)} && document.querySelector("[data-tags]")`);
}, some);

inBrowser("a tag that does not exist says so", "/tag/77", wide, async (page) => {
  await until(page, `heading() === "Kein solches Schlagwort"`);
}, some);

inBrowser("without tags, the menu has no part for them", "/mailbox/100", wide, async (page) => {
  await until(page, rows);
  assert.equal(await ask(page, `!!${part}`), false);
});

inBrowser("dropping can be taken back", "/mailbox/100", { ...wide, height: 1200 }, async (page, api) => {
  await until(page, `${rows} && ${row("Büro")}`);
  const [one] = await first(page, 1);
  await pickUp(page, message(one));
  await carry(page, row("Büro"));
  await letGo(page, row("Büro"));
  await until(page, `${labels(one)}.includes("Büro")`);
  await click(page, "Rückgängig"); // once the server has answered
  await until(page, `!${labels(one)}.includes("Büro")`);
  await happens(() => actions(api).length === 2); // the page shows it before
  assert.deepEqual(actions(api).map((a) => [a.ids, a.action]), [[[one], "tag"], [[one], "untag"]]);
}, some);

inBrowser("standard tags of other programs come with their names, and stay away once deleted", "/settings/mail", wide, async (page, api) => {
  await until(page, `document.querySelector("main").innerText.includes("Zu erledigen") && button("Zu erledigen bearbeiten")`);
  assert.deepEqual(sent(api, "POST /tags").map((x) => [x.name, x.keyword]), [["Wichtig", "$label1"], ["Zu erledigen", "$label4"]]);
  assert.equal(await ask(page, "!!button('holiday hinzufügen')"), true);
  await click(page, "Wichtig löschen");
  await click(page, "Nur in Scrinium");
  await until(page, "!button('Wichtig löschen')");
  await happens(() => api.asked.some((a) => /^DELETE \/tags\/1$/.test(a)));
  await page.reload();
  await until(page, "button('Zu erledigen bearbeiten') && !button('Wichtig löschen')");
  assert.equal(sent(api, "POST /tags").length, 2);
  await click(page, "holiday hinzufügen");
  await until(page, "button('holiday bearbeiten')");
}, { keywords: { 1002: ["$label1", "holiday"], 1005: ["$label4"] } });

inBrowser("in the settings: create, rename, sort and delete everywhere", "/settings/mail", { ...wide, height: 1200 }, async (page, api) => {
  const names = "[...document.querySelector('ul[aria-label=Schlagwörter]').querySelectorAll('li > span.truncate')].map((s) => s.innerText).join()";
  await until(page, `${names} === "Steuer,Büro,Reise"`);
  await click(page, "Schlagwort anlegen");
  await type(page, "Name", "Verein");
  await click(page, "Speichern");
  await until(page, `${names} === "Steuer,Büro,Reise,Verein"`);
  await click(page, "Büro bearbeiten");
  await type(page, "Name", "Arbeit");
  await ask(page, `[...document.querySelectorAll("main button")].find((b) => b.ariaLabel === "Farbe #2e7470").click()`);
  await click(page, "Speichern");
  await until(page, `${names} === "Steuer,Arbeit,Reise,Verein"`);
  assert.deepEqual(sent(api, "PUT /tags/2"), [{ name: "Arbeit", color: "#2e7470" }]);
  await click(page, "Reihenfolge von Steuer");
  await click(page, "Nach unten");
  await until(page, `${names} === "Arbeit,Steuer,Reise,Verein"`);
  await happens(() => sent(api, "PUT /tags/order").length === 1);
  assert.deepEqual(sent(api, "PUT /tags/order"), [{ ids: [2, 1, 3, 4] }]);
  await click(page, "Steuer löschen");
  await click(page, "Auch von allen Nachrichten");
  await until(page, `${names} === "Arbeit,Reise,Verein"`);
  assert.ok(api.addresses.some((a) => a.includes("/tags/1?messages=1")), String(api.addresses.filter((a) => a.includes("/tags/1"))));
}, some);

inBrowser("a rule can set one", "/settings/accounts/1/rules", { ...wide, height: 1200 }, async (page, api) => {
  await click(page, "Neue Regel");
  await until(page, field("Schlagwort"));
  await until(page, "document.activeElement === document.querySelector('main input[aria-label=Text]')");
  await page.type("shop@example.org");
  await pick(page, "Wohin damit", "stays");
  await pick(page, "Schlagwort", "steuer");
  await ask(page, "document.querySelector('main form').requestSubmit()");
  await until(page, `document.querySelector("main").innerText.includes("bekommt das Schlagwort „Steuer“")`);
  await happens(() => api.asked.some((a) => a.startsWith("PUT /accounts/1/rules") && a.includes('"tag":"steuer"')));
}, some);

inBrowser("on a phone, the menu has them", "/mailbox/100", phone, async (page) => {
  await until(page, `${rows} && all("[data-menu]")[0]`);
  await ask(page, "all('[data-menu]')[0].click()");
  await until(page, `${drawer} && ${row("Steuer")}`);
  await ask(page, `${row("Steuer")}.querySelector("button").click()`);
  await until(page, `!${drawer} && ${at("/tag/1")} && ${message(1002)}`);
}, some);
});
