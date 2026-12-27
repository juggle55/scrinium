// Contacts that look the same, in a real browser with a made-up API. See browser.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, inBrowser, phone, tooSmall, until, wide } from "../browser.mjs";
import { notice } from "../writing.mjs";

const pairs = [{ contact: 1, other: 2, same: ["email", "name"] }, { contact: 3, other: 5, same: ["phone"] }];
const page1 = "/contacts/duplicates";
const main = "document.querySelector('[data-panel]')";
const cards = `[...${main}.querySelectorAll("[data-duplicate]")]`;
const says = (text, yes = true) => `${main}.innerText.includes(${JSON.stringify(text)}) === ${yes}`;
const part = (name) => `[...${main}.querySelectorAll("section")].find((s) => s.ariaLabel === ${JSON.stringify(name)})`;
const radio = (choice, n) => `${main}.querySelectorAll('[data-choice="${choice}"] input')[${n}]`;
const asked = (api, start) => api.asked.filter((a) => a.startsWith(`${start} `)).map((a) => JSON.parse(a.slice(start.length + 1)));

describe("duplicate contacts", { concurrency: 4 }, () => {
inBrowser("the column leads to them, and pairs that are not the same go", "/contacts", wide, async (page, api) => {
  await click(page, "Doppelte Kontakte");
  await until(page, `location.pathname === ${JSON.stringify(page1)} && heading().includes("Doppelte Kontakte") && ${cards}.length === 2`);
  assert.ok(await ask(page, `${cards}[0].innerText.includes("gleiche E-Mail-Adresse und gleicher Name") && ${cards}[1].innerText.includes("gleiche Telefonnummer")`));
  await ask(page, `[...${cards}[0].querySelectorAll("button")].find((b) => b.innerText === "Nicht derselbe").click()`);
  await until(page, `${cards}.length === 1 && ${notice}?.includes("nicht mehr zusammen")`);
  assert.deepEqual(asked(api, "POST /contacts/duplicates/ignore"), [{ contact: 1, other: 2 }]);
  await ask(page, `[...${cards}[0].querySelectorAll("button")].find((b) => b.innerText === "Nicht derselbe").click()`);
  await until(page, says("Kein Kontakt sieht aus wie ein anderer."));
  await page.reload();
  await until(page, says("Kein Kontakt sieht aus wie ein anderer."));
}, { duplicates: pairs });

inBrowser("in the column, only one of them is chosen, and a group leads to its list", page1, wide, async (page) => {
  const chosen = "[...document.querySelectorAll('nav [aria-current=page] span[title]')].filter(visible).map((s) => s.title).join()";
  await until(page, `${cards}.length === 2 && ${chosen} === "Doppelte Kontakte"`);
  await click(page, "Chor");
  await until(page, `location.pathname === "/contacts" && heading() === "Chor" && ${chosen} === "Chor"`);
}, { duplicates: pairs, groups: [{ name: "Chor", members: [1] }] });

inBrowser("without any, the column does not mention them", "/contacts", wide, async (page) => {
  await until(page, "button('Neue Gruppe') && document.querySelectorAll('[data-list] li[data-contact]').length > 0");
  assert.equal(await ask(page, "!!button('Doppelte Kontakte')"), false);
});

for (const size of [wide, phone]) {
  inBrowser(`two contacts become one, and two again, at ${size.width} px`, page1, size, async (page, api) => {
    Object.assign(api.contacts.find((c) => c.id === 2), { birthday: "1980-01-02", addressBookId: 2, note: "Zwei" });
    const [one, other] = [1, 2].map((id) => structuredClone(api.contacts.find((c) => c.id === id)));
    await until(page, `${cards}.length === 2`);
    await click(page, `${one.name} und ${other.name} vergleichen`);
    await until(page, `heading().includes("Aus zwei Kontakten einen machen") && ${part("So sieht er danach aus")}`);
    assert.ok(await ask(page, `${part("Erster Kontakt")}.innerText.includes(${JSON.stringify(one.name)}) && ${part("Zweiter Kontakt")}.innerText.includes("Zwei")`));
    // All addresses and numbers of both are in it.
    const result = await ask(page, `${part("So sieht er danach aus")}.innerText`);
    for (const { value } of [...one.emails, ...other.emails, ...one.phones, ...other.phones]) {
      assert.ok(result.includes(value), `${value} in ${result}`);
    }
    // The other name, and the address book of the other one, which then stays.
    await ask(page, `${radio("name", 1)}.click()`);
    await until(page, `${part("So sieht er danach aus")}.innerText.includes(${JSON.stringify(other.name)})`);
    await ask(page, `${radio("book", 1)}.click()`);
    await until(page, `${part("So sieht er danach aus")}.innerText.includes("Club") && !button("Einen daraus machen").disabled`);
    await click(page, "Einen daraus machen");
    await until(page, `${notice}?.includes(${JSON.stringify(`Jetzt ist es ein Kontakt: ${other.name}`)}) && ${cards}.length === 1`);
    const [{ take, ...merger }] = asked(api, "POST /contacts/merge");
    assert.deepEqual(merger, { keep: 2, keepEtag: other.etag, remove: 1, removeEtag: one.etag });
    // Compared with the one that stays: its name is right already, and the rest comes from the first.
    assert.equal(take.name, false);
    assert.equal(take.birthday, !!one.birthday);
    assert.equal(api.contacts.some((c) => c.id === 1), false);
    assert.deepEqual(api.groups[0].members, [2]);
    await click(page, "Rückgängig");
    await until(page, `${notice}?.includes("Beide Kontakte sind wieder da.") && ${cards}.length === 2`);
    assert.deepEqual(api.groups[0].members, [1]);
  }, { duplicates: pairs, readOnlyBooks: [], groups: [{ name: "Chor", members: [1] }] });
}

inBrowser("what has no place, and what did not work, is said", page1, wide, async (page) => {
  await until(page, `${cards}.length === 2`);
  await ask(page, `[...${cards}[1].querySelectorAll("button")].find((b) => b.innerText === "Vergleichen").click()`);
  await until(page, `${says("das geht verloren")} && ${says("TITLE: Vorstand")}`);
  await click(page, "Einen daraus machen");
  await until(page, `${notice}?.includes("Lösche ihn selbst.")`);
  assert.equal(await ask(page, "!!button('Rückgängig')"), false);
}, { duplicates: pairs, merging: { dropped: ["TITLE: Vorstand"], warning: [{ code: "mergedButKept", text: "The contact that stays has everything now." }] } });

inBrowser("someone else changes one of them meanwhile", page1, wide, async (page, api) => {
  await until(page, `${cards}.length === 2`);
  await ask(page, `[...${cards}[1].querySelectorAll("button")].find((b) => b.innerText === "Vergleichen").click()`);
  await until(page, "button('Einen daraus machen') && !button('Einen daraus machen').disabled");
  Object.assign(api.contacts.find((c) => c.id === 3), { etag: "9", note: "Neu von anderswo" });
  await click(page, "Einen daraus machen");
  await until(page, `${main}.querySelector("[role=alert]") && ${part("Erster Kontakt")}.innerText.includes("Neu von anderswo")`);
  assert.equal(api.contacts.length > 5, true);
  // With what is there now, it works.
  await until(page, "!button('Einen daraus machen').disabled");
  await click(page, "Einen daraus machen");
  await until(page, `${notice}?.includes("Jetzt ist es ein Kontakt")`);
}, { duplicates: pairs });

inBrowser("the way back leads to the list, and then to the contacts", "/contacts", phone, async (page) => {
  await ask(page, "document.querySelector('[data-menu]').click()");
  await click(page, "Doppelte Kontakte");
  await until(page, `${main} && ${cards}.length === 2 && location.pathname === ${JSON.stringify(page1)}`);
  await ask(page, `[...${cards}[0].querySelectorAll("button")].find((b) => b.innerText === "Vergleichen").click()`);
  await until(page, "button('Einen daraus machen')");
  await click(page, "Zurück zu den doppelten Kontakten");
  await until(page, `${main} && ${cards}.length === 2`);
  await click(page, "Zurück zu");
  await until(page, "location.pathname === '/contacts' && heading() === 'Kontakte'");
}, { duplicates: pairs });

for (const width of [320, 390, 768, 1280]) {
  inBrowser(`long texts fit, and nothing is too small at ${width} px`, page1, { width, height: 900 }, async (page) => {
    const fits = async (what) => {
      assert.deepEqual(await ask(page, tooSmall(width < 768 ? 48 : 44)), [], what);
      assert.deepEqual(await ask(page, `[document.documentElement.scrollWidth - innerWidth, ...all("[data-panel], [data-panel] div, [data-panel] section").filter((el) => el.scrollWidth > el.clientWidth + 1 && !/hidden/.test(getComputedStyle(el).overflowX)).map((el) => el.outerHTML.slice(0, 160))]`), [0], what);
    };
    await until(page, `${main} && ${cards}.length === 2`);
    await fits("list");
    await ask(page, `[...${cards}[0].querySelectorAll("button")].find((b) => b.innerText === "Vergleichen").click()`);
    await until(page, "button('Einen daraus machen') && !button('Einen daraus machen').disabled");
    await fits("both");
    await ask(page, "button('Einen daraus machen').scrollIntoView()");
    await fits("the end");
  }, { duplicates: pairs, long: true, photos: [1, 2], merging: { dropped: ["X-LONG: " + "y".repeat(200)] } });
}
});
