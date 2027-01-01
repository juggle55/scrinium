// Sharing in a real browser, with a made-up API. See browser.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, inBrowser, phone, tooSmall, until, wide } from "../browser.mjs";
import { areas, dialog, entry, nav, open, sent } from "../settings.mjs";

const inDialog = (text) => `${dialog}?.innerText.includes(${JSON.stringify(text)})`;
const select = (name) => `[...(${dialog}?.querySelectorAll("select") ?? [])].find((s) => (s.ariaLabel ?? s.closest("label").innerText.split("\\n")[0].trim()) === ${JSON.stringify(name)})`;
async function pick(page, name, option) {
  await until(page, `[...(${select(name)}?.options ?? [])].some((o) => o.text === ${JSON.stringify(option)})`);
  await ask(page, `(() => { const s = ${select(name)}; Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, "value").set.call(s, [...s.options].find((o) => o.text === ${JSON.stringify(option)}).value); s.dispatchEvent(new Event("change", { bubbles: true })); })()`);
}
const press = (page, name) => ask(page, `[...${dialog}.querySelectorAll("button")].find((b) => (b.ariaLabel ?? b.innerText).trim() === ${JSON.stringify(name)}).click()`);
const done = async (condition) => {
  for (const end = Date.now() + 30_000; !condition(); ) {
    assert.ok(Date.now() < end, String(condition));
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
};
const received = () => [
  { id: 1, kind: "account", owner: "anna", name: "Choir", permission: "write", hidden: false },
  { id: 2, kind: "mailbox", owner: "anna", name: "INBOX", account: "Home", permission: "read", hidden: false },
  { id: 3, kind: "calendar", owner: "tom", name: "Holidays", permission: "read", hidden: true },
];

describe("sharing", { concurrency: 4 }, () => {
/** Where each kind is shared, and what the dialog says that it means. */
const places = {
  "account/1": ["/settings/accounts", async (page) => click(page, "Personal teilen"), "alle Ordner, auch die, die du später anlegst"],
  "mailbox/150": ["/mailbox/150", async (page) => click(page, "Bills teilen"), "Andere sehen diesen Ordner in Scrinium, und keinen anderen."],
  "calendar/1": ["/calendar", async (page) => { await click(page, "Kalender Family ändern"); await until(page, dialog); await press(page, "Teilen"); }, "Bei privaten Terminen sehen sie nur, dass du beschäftigt bist"],
  "addressbook/1": ["/contacts", async (page) => { await click(page, "Mehr zu Contacts"); await until(page, "document.querySelector('[role=menu]')"); await ask(page, "[...document.querySelectorAll('[role=menuitem]')].find((i) => i.innerText.includes('ändern')).click()"); await until(page, dialog); await press(page, "Teilen"); }, "aber nicht in den Kontakten ihres Handys"],
};
for (const [key, [path, start, says]] of Object.entries(places)) {
  inBrowser(`sharing ${key}, changing it and stopping`, path, wide, async (page, api) => {
    await start(page);
    await until(page, `${inDialog(says)} && ${inDialog("Noch mit niemandem geteilt.")} && ${select("Person")}`);
    await ask(page, `${dialog}.querySelector("form").requestSubmit()`); // the browser asks for a person
    await pick(page, "Person", "anna");
    // Nobody who is locked, and not oneself.
    assert.deepEqual(await ask(page, `[...${select("Person")}.options].map((o) => o.text)`), ["Auswählen …", "anna", "lucy", "tom"]);
    await press(page, "Teilen");
    await until(page, `${select("Was anna darf")}?.value === "read"`);
    assert.deepEqual(sent(api, `PUT /shares/${key}/2`), [{ permission: "read" }]);
    assert.ok(!(await ask(page, `[...${select("Person")}.options].some((o) => o.text === "anna")`)));
    await pick(page, "Was anna darf", "Lesen und ändern");
    await until(page, `${select("Was anna darf")}?.value === "write" && !${select("Was anna darf")}.disabled`);
    assert.equal(api.shares.get(key)[0].permission, "write");
    await press(page, "Nicht mehr mit anna teilen");
    await until(page, inDialog("Noch mit niemandem geteilt."));
    assert.deepEqual(api.shares.get(key), []);
    await page.press("Escape");
    await until(page, `!${dialog}`);
  }, { });
}

inBrowser("a connection that is only read offers only that, and keeps what is there", "/settings/accounts", wide, async (page, api) => {
  await click(page, "Personal teilen");
  await until(page, `${inDialog("Scrinium liest das selbst nur.")} && ${select("Was tom darf")}?.value === "write"`);
  await pick(page, "Person", "anna");
  assert.equal(await ask(page, `[...${select("Was erlaubt ist")}.options].find((o) => o.value === "write").disabled`), true);
  await press(page, "Teilen");
  await until(page, select("Was anna darf"));
  assert.deepEqual(sent(api, "PUT /shares/account/1/2"), [{ permission: "read" }]);
}, { readOnly: [1], shares: { "account/1": [{ id: 5, name: "tom", permission: "write", locked: false }] } });

for (const view of [wide, phone]) {
  inBrowser(`shares that another program has ended are told until they are read, ${view.width} pixels wide`, "/settings/accounts", view, async (page, api) => {
    const says = (name) => `document.body.innerText.includes("„Family/Kids“ war vom 01.05.2026 bis 30.12.2026 mit ${name} geteilt.")`;
    await until(page, `${says("anna")} && ${says("tom")}`);
    // Both are about the same account, and one button is enough.
    assert.equal(await ask(page, `[...document.querySelectorAll("button")].filter((b) => b.innerText === "Verstanden").length`), 1);
    if (view === phone) {
      assert.deepEqual(await ask(page, tooSmall(44)), []);
    }
    await click(page, "Verstanden");
    await until(page, `!document.body.innerText.includes("Family/Kids") && ![...document.querySelectorAll("button")].some((b) => b.innerText === "Verstanden")`);
    for (const id of [7, 8]) {
      assert.equal(api.asked.filter((a) => a.startsWith(`DELETE /shares/ended/${id}`)).length, 1);
    }
  }, { endedShares: [{ id: 7, accountId: 1, folder: "Family/Kids", with: "anna", since: "2026-05-01T10:00:00Z", at: "2026-12-30T10:00:00Z" }, { id: 8, accountId: 1, folder: "Family/Kids", with: "tom", since: "2026-05-01T10:00:00Z", at: "2026-12-30T10:00:00Z" }] });
}

inBrowser("someone who is locked keeps the share, and it can end", "/settings/accounts", phone, async (page, api) => {
  await click(page, "Personal teilen");
  await until(page, inDialog("grandpa · gesperrt"));
  await press(page, "Nicht mehr mit grandpa teilen");
  await done(() => api.shares.get("account/1").length === 0);
}, { shares: { "account/1": [{ id: 3, name: "grandpa", permission: "read", locked: true }] } });

inBrowser("nobody else in this Scrinium", "/settings/accounts", wide, async (page) => {
  await click(page, "Personal teilen");
  await until(page, inDialog("In diesem Scrinium gibt es noch niemand anderen."));
  assert.equal(await ask(page, `!!${dialog}.querySelector("form")`), false);
}, { users: {} });

inBrowser("the log says who has changed how much, and where", "/settings/accounts", wide, async (page) => {
  await click(page, "Personal teilen");
  await until(page, `${dialog}?.querySelector("summary")`);
  await ask(page, `${dialog}.querySelector("summary").click()`);
  await until(page, `${inDialog("anna: 3 Nachrichten in den Papierkorb gelegt, in Posteingang")} && ${inDialog("tom: 1 Nachricht als gelesen markiert, in Travel")} && ${inDialog("ohne Betreff und Text")}`);
}, { shareLog: [
  { at: "2026-12-24T07:00:00Z", who: "anna", action: "trash", count: 3, name: "INBOX" }, { at: "2026-12-23T07:00:00Z", who: "tom", action: "seen", count: 1, name: "Travel" },
] });

inBrowser("sharing that does not work says why", "/settings/accounts", wide, async (page) => {
  await click(page, "Personal teilen");
  await pick(page, "Person", "anna");
  await press(page, "Teilen");
  await until(page, `${dialog}.querySelector("[role=alert]")?.innerText.startsWith("Das hat nicht geklappt")`);
  await until(page, `[...${dialog}.querySelectorAll("button")].find((b) => b.innerText === "Teilen" && !b.disabled)`);
}, { failing: ["PUT /shares/account/1/2"] });

inBrowser("only folders of one account can be shared from their list", "/", wide, async (page) => {
  await until(page, "heading() === 'Posteingänge' && document.querySelectorAll('[data-list] li[data-message]').length > 0");
  assert.equal(await ask(page, `all("[data-list] button").some((b) => b.ariaLabel?.endsWith("teilen"))`), false);
});

for (const size of [phone, wide]) {
  inBrowser(`what others share, by whose it is, at ${size.width} px`, "/settings/shared", size, async (page, api) => {
    const main = "document.querySelector('main').innerText";
    await until(page, `${open("shared")} && ${main}.includes("Geteilt von anna")`);
    const text = await ask(page, main);
    for (const line of ["Mailkonto · Lesen und ändern", "Posteingang", "Ordner in Home · Nur lesen", "Geteilt von tom", "Kalender · Nur lesen"]) {
      assert.ok(text.includes(line), line);
    }
    const box = (name) => `document.querySelector("input[aria-label='${name} anzeigen']")`;
    assert.deepEqual(await ask(page, `[${box("Choir von anna")}.checked, ${box("Holidays von tom")}.checked]`), [true, false]);
    await ask(page, `${box("Choir von anna")}.click()`);
    await until(page, `!${box("Choir von anna")}.checked`);
    await done(() => sent(api, "PATCH /shared/1").length === 1);
    assert.deepEqual(sent(api, "PATCH /shared/1"), [{ hidden: true }]);
    assert.deepEqual(await ask(page, tooSmall(size === phone ? 48 : 44)), []);

    // The owner changes something meanwhile.
    api.share(received().slice(2));
    await until(page, `!${main}.includes("anna") && ${main}.includes("Holidays")`);
    api.share([]);
    await until(page, `${main}.includes("Noch teilt niemand etwas mit dir.")`);
  }, { received: received() });
}

for (const width of [320, 390, 768, 1440]) {
  inBrowser(`the dialog fits and is large enough at ${width} px`, "/settings/accounts", { width, height: 700 }, async (page) => {
    await click(page, "Personal teilen");
    await until(page, `${select("Was anna darf")} && ${select("Person")}`);
    await ask(page, `${dialog}.querySelector("summary").click()`);
    assert.equal(await ask(page, `${dialog}.scrollWidth <= ${dialog}.clientWidth && document.documentElement.scrollWidth <= innerWidth`), true);
    const least = width < 768 ? 48 : 44;
    const small = await ask(page, `[...${dialog}.querySelectorAll("button, select, summary")].filter((e) => e.getBoundingClientRect().height < ${least} || e.getBoundingClientRect().width < ${least}).map((e) => e.outerHTML.slice(0, 120))`);
    assert.deepEqual(small, []);
  }, { shares: { "account/1": [{ id: 2, name: "anna", permission: "read", locked: false }, { id: 5, name: "tom" + "m".repeat(50), permission: "write", locked: true }] } });
}

inBrowser("the area has its place in the list", "/settings", phone, async (page) => {
  await until(page, entry("/settings/shared"));
  assert.deepEqual(await ask(page, `[...${nav}.querySelectorAll("button")].map((b) => b.innerText.split("\\n")[0])`), Object.values(areas));
});
});
