// Rules and holiday replies on the mail server, in a real browser with a made-up API. See browser.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, happens, inBrowser, phone, quiet, tooSmall, until, wide, time } from "../browser.mjs";
import { at, dialog, discard, entry, field, pick, sent, stay, type } from "../settings.mjs";
import { notice } from "../writing.mjs";

const page1 = "/settings/accounts/1/rules";
const rule = (text, then = {}, change = {}) => ({ off: false, any: false, if: [{ field: "subject", match: "contains", text }], then: { trash: false, read: false, star: false, stop: true, ...then }, ...change });
const rules = [rule("one", { folder: "Travel" }), rule("two", { trash: true }), rule("three", { read: true })];
const reply = { on: true, until: "2027-01-06T08:00:00.000Z", subject: "Nicht da", text: "Bis Januar!", days: 7 };

const says = (text, yes = true) => `${time('document.querySelector("main").innerText')}.includes(${JSON.stringify(text)}) === ${yes}`;
const shown = "[...document.querySelectorAll('main li[data-rule] label > span')].map((s) => s.innerText.split('“')[0].split('„')[1]).join()";
const puts = (api, id = 1) => sent(api, `PUT /accounts/${id}/rules`);
const box = (name) => `[...document.querySelectorAll("main input[type=checkbox]")].find((c) => (c.ariaLabel ?? c.closest("label").innerText.trim()) === ${JSON.stringify(name)})`;
const labelled = (name) => `[...document.querySelectorAll("main [aria-label]")].find((e) => e.ariaLabel === ${JSON.stringify(name)} && e.matches("select, input"))`;
const inDialog = (page, name) => ask(page, `[...${dialog}.querySelectorAll("button")].find((b) => b.innerText.trim() === ${JSON.stringify(name)}).click()`);
/** Picks something in the menu that is open or that a button opens. */
const menu = async (page, button, item) => {
  await click(page, button);
  await until(page, "document.querySelector('[role=menu]')");
  await ask(page, `[...document.querySelectorAll("[role=menuitem]")].find((i) => i.innerText.trim() === ${JSON.stringify(item)}).click()`);
};
const choose = (page, name, value) =>
  ask(page, `(() => { const f = ${labelled(name)}; Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, "value").set.call(f, ${JSON.stringify(value)}); f.dispatchEvent(new Event("change", { bubbles: true })); })()`);
const fill = async (page, element, text) => {
  await until(page, element);
  await ask(page, `(${element}.focus(), ${element}.select?.())`);
  await page.type(text);
};

describe("rules and holiday replies", { concurrency: 4 }, () => {
for (const size of [wide, phone]) {
  inBrowser(`a rule is added, changed and deleted at ${size.width} px`, "/settings/accounts", size, async (page, api) => {
    await until(page, entry(page1));
    await ask(page, `${entry(page1)}.click()`);
    await until(page, `${at(page1)} && heading() === "Regeln und Abwesenheit von Personal" && ${says("Es gibt noch keine Regeln.")}`);
    await click(page, "Neue Regel");
    await until(page, `document.activeElement === ${labelled("Text")}`);
    await page.type("Rechnung");
    await choose(page, "Bedingung 1", "subject");
    // Without a decision where the mail goes, nothing is stored.
    await click(page, "Speichern");
    assert.equal(await ask(page, `${field("Wohin damit")}.validity.valueMissing`), true);
    const folders = await ask(page, `[...${field("Wohin damit")}.options].map((o) => o.innerText)`);
    assert.ok(folders.includes("Bills / 2025") && folders.filter((f) => f === "Papierkorb").length === 1 && !folders.includes("Posteingang") && !folders.includes("Entwürfe"), String(folders));
    await pick(page, "Wohin damit", "/Bills/2025");
    await ask(page, `${box("Als gelesen markieren")}.click()`);
    await click(page, "Weitere Bedingung");
    await until(page, `document.activeElement === [...document.querySelectorAll("main input[aria-label=Text]")][1]`);
    await choose(page, "Bedingung 2", "larger");
    await choose(page, "Wie viel zutreffen muss", "any");
    await click(page, "Speichern");
    await until(page, says("Betreff enthält „Rechnung“ oder Größe über 5 MB"));
    assert.ok(await ask(page, says("In „Bills / 2025“ verschieben · Als gelesen markieren")));
    const first = { off: false, any: true, if: [{ field: "subject", match: "contains", text: "Rechnung" }, { field: "larger", size: 5120 }], then: { trash: false, read: true, star: false, stop: true, folder: "Bills/2025" } };
    assert.deepEqual(puts(api), [{ rules: [first], reply: { on: false, subject: "", text: "", days: 0 }, include: "", version: "" }]);

    await click(page, "Regel 1 bearbeiten");
    await until(page, field("Wohin damit"));
    await click(page, "Bedingung 2 entfernen");
    await pick(page, "Wohin damit", "trash");
    await click(page, "Speichern");
    await until(page, says("In den Papierkorb verschieben"));
    assert.deepEqual(api.rules.of(1).rules, [{ ...first, if: [first.if[0]], then: { trash: true, read: true, star: false, stop: true } }]);

    await menu(page, "Mehr zu Regel 1", "Löschen");
    await until(page, `${dialog}?.innerText.includes("Betreff enthält „Rechnung“")`);
    await inDialog(page, "Löschen");
    await until(page, says("Es gibt noch keine Regeln."));
    await happens(() => api.rules.of(1).rules.length === 0);
    // The list says so without asking again.
    await click(page, "Zurück zu den Konten");
    await until(page, `${at("/settings/accounts")} && document.activeElement === ${entry(page1)}`);
  });
}

inBrowser("rules are sorted and switched off at once, one request after the other", page1, wide, async (page, api) => {
  await until(page, `${shown} === "one,two,three"`);
  const go = api.slowDown("PUT /accounts/1/rules");
  await menu(page, "Mehr zu Regel 3", "Nach oben");
  await until(page, `${shown} === "one,three,two" && document.activeElement?.ariaLabel === "Mehr zu Regel 2"`);
  await menu(page, "Mehr zu Regel 2", "Nach oben");
  await until(page, `${shown} === "three,one,two" && document.activeElement?.ariaLabel === "Mehr zu Regel 1"`);
  await ask(page, `${box("Regel 3 anwenden")}.click()`);
  await until(page, `!${box("Regel 3 anwenden")}.checked`);
  assert.ok(puts(api).length <= 1);
  go();
  await happens(() => puts(api).length === 3 && api.rules.of(1).rules[2].off);
  assert.deepEqual(api.rules.of(1).rules, [rules[2], rules[0], { ...rules[1], off: true }]);
  assert.equal(await ask(page, `${shown} + ${box("Regel 3 anwenden")}.checked`), "three,one,twofalse");
}, { sieve: { rules } });

inBrowser("a rule that was changed elsewhere is not overwritten", page1, wide, async (page, api) => {
  await click(page, "Regel 2 bearbeiten");
  await fill(page, labelled("Text"), "neu");
  api.rules.changeElsewhere(1, { rules: [rules[2], rules[1]] });
  await click(page, "Speichern");
  await until(page, `${says("Die Regeln wurden inzwischen anderswo geändert")} && ${shown} === "three" && ${labelled("Text")}.value === "neu"`);
  assert.deepEqual(api.rules.of(1).rules, [rules[2], rules[1]]);
  // With the new ones in view, it can be stored.
  await click(page, "Speichern");
  await until(page, `${shown} === "three,neu"`);
  assert.deepEqual(api.rules.of(1).rules, [rules[2], rule("neu", { trash: true })]);
}, { sieve: { rules } });

inBrowser("what the mail server refuses stays in the form, and leaving asks", page1, wide, async (page, api) => {
  await click(page, "Regel 1 bearbeiten");
  await fill(page, labelled("Text"), "refuse");
  await click(page, "Speichern");
  await until(page, says("Der Mailserver hat die Regeln nicht angenommen."));
  assert.equal(await ask(page, `${labelled("Text")}.value`), "refuse");
  await click(page, "Abbrechen");
  await until(page, `${dialog}?.innerText.includes("Die Regel ist noch nicht gespeichert.")`);
  await stay(page);
  // Another form takes the place of this one, with its own content.
  await click(page, "Regel 2 bearbeiten");
  await until(page, dialog);
  await discard(page);
  await until(page, `${labelled("Text")}?.value === "two" && !${dialog}`);
  assert.deepEqual(api.rules.of(1).rules, rules);
}, { sieve: { rules } });

inBrowser("a folder can be created for a rule, and one that is gone is named", page1, wide, async (page, api) => {
  await until(page, says("Den Ordner „Old“ gibt es nicht mehr."));
  await click(page, "Regel 1 bearbeiten");
  await until(page, `${field("Wohin damit")}?.selectedOptions[0].innerText === "Old (gibt es nicht mehr)"`);
  await click(page, "Neuer Ordner");
  await until(page, `${dialog}?.querySelector("input")`);
  await page.type("Rechnungen");
  await page.press("Enter");
  await until(page, `!${dialog} && ${field("Wohin damit")}.value === "/Rechnungen"`);
  await click(page, "Speichern");
  await until(page, `${says("In „Rechnungen“ verschieben")} && ${says("gibt es nicht mehr", false)}`);
  assert.equal(api.rules.of(1).rules[0].then.folder, "Rechnungen");
}, { sieve: { rules: [rule("old", { folder: "Old" })] } });

const item = (name) => `[...document.querySelectorAll("[role=menuitem]")].find((i) => i.innerText.trim() === ${JSON.stringify(name)})`;
/** The menu of the open message. */
const openMenu = async (page) => {
  const more = `document.querySelector('main [aria-label="Mehr"]:not(:disabled)')`;
  await until(page, `document.querySelector("main article h1") && ${more} && !button("Antworten").disabled`);
  await ask(page, `${more}.click()`);
};
for (const [what, lists, first] of [["sender", {}, { field: "sender", match: "is", text: "" }], ["list", { 1002: "news.example.org" }, { field: "list", match: "is", text: "news.example.org" }]]) {
  inBrowser(`a rule from a message is about its ${what}, and the way back leads to the message`, "/mailbox/100/m/1002", what === "list" ? phone : wide, async (page, api) => {
    await openMenu(page);
    await until(page, item("Regel daraus machen …"));
    await ask(page, `${item("Regel daraus machen …")}.click()`);
    const text = first.text || api.messages.find((m) => m.id === 1002).fromAddr;
    await until(page, `${at(page1)} && ${labelled("Text")}?.value === ${JSON.stringify(text)} && ${labelled("Bedingung 1")}.value === ${JSON.stringify(first.field)}`);
    await until(page, `document.activeElement === ${field("Wohin damit")}`);
    await page.reload();
    await until(page, `${labelled("Text")}?.value === ${JSON.stringify(text)}`);
    await pick(page, "Wohin damit", "/Travel");
    await click(page, "Speichern");
    await until(page, `${says("In „Travel“ verschieben")} && !${labelled("Text")}`);
    assert.deepEqual(api.rules.of(1).rules, [{ off: false, any: false, if: [{ ...first, text }], then: { trash: false, read: false, star: false, stop: true, folder: "Travel" } }]);
    await page.reload(); // the form does not come back
    await until(page, `${says("In „Travel“ verschieben")} && !${labelled("Text")}`);
    await page.run("history.back()");
    await until(page, `${at("/mailbox/100/m/1002")} && document.querySelector("main article h1")`);
  }, { lists });
}

for (const [why, path, options] of [["is only read", "/m/1002", { readOnly: [1] }], ["is of someone else", "/mailbox/800/m/8001", { sharedMail: true }]]) {
  inBrowser(`there is no rule from a message if the account ${why}`, path, wide, async (page, api) => {
    await openMenu(page);
    await until(page, item("Drucken"));
    await quiet(api);
    assert.equal(await ask(page, "document.querySelector('[role=menu]').innerText.includes('Regel')"), false);
  }, options);
}

inBrowser("a holiday reply is switched on, shown everywhere, and switched off", page1, wide, async (page, api) => {
  await until(page, says("Es ist keine Antwort eingeschaltet."));
  await click(page, "Abwesenheitsantwort schreiben");
  await fill(page, field("Text"), "Bin im Urlaub.");
  await pick(page, "Derselbe Absender bekommt sie wieder", "3");
  const set = (name, value) => ask(page, `(() => { const f = ${field(name)}; Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(f, "${value}"); f.dispatchEvent(new Event("input", { bubbles: true })); })()`);
  await set("Bis", "2027-01-06T08:00");
  await click(page, "Einschalten");
  await until(page, says("Eingeschaltet bis Mi. 6. Jan., 08:00"));
  // The time is that of the browser, which is in Berlin.
  assert.deepEqual(puts(api)[0].reply, { on: true, subject: "", text: "Bin im Urlaub.", days: 3, until: "2027-01-06T07:00:00.000Z" });

  await click(page, "Zurück zu den Konten");
  await until(page, says("Abwesenheitsantwort: Eingeschaltet bis Mi. 6. Jan., 08:00"));
  for (const path of ["/mailbox/100", "/"]) {
    await ask(page, `(history.pushState(null, "", "${path}"), dispatchEvent(new Event("popstate")))`);
    await until(page, `${time(`folders()?.querySelector("[data-away]")?.innerText`)}.includes("Abwesenheitsantwort bis Mi. 6. Jan., 08:00")`);
  }
  await ask(page, `folders().querySelector("[data-away]").click()`);
  await until(page, at(page1));
  await click(page, "Ausschalten");
  await until(page, says("Es ist keine Antwort eingeschaltet."));
  await happens(() => !api.rules.of(1).reply.on);
  assert.equal(api.rules.of(1).reply.text, "Bin im Urlaub."); // for the next time
  await ask(page, `(history.pushState(null, "", "/"), dispatchEvent(new Event("popstate")))`);
  await until(page, `folders() && !folders().querySelector("[data-away]")`);
});

inBrowser("changing the text of a reply keeps its times", page1, phone, async (page, api) => {
  await click(page, "Ändern");
  await fill(page, field("Betreff"), "Weg");
  await click(page, "Speichern");
  await until(page, `${says("Weg")} && !${field("Betreff")}`);
  assert.deepEqual(api.rules.of(1).reply, { ...reply, subject: "Weg" });
}, { sieve: { reply } });

inBrowser("a reply whose time is over keeps its text for the next one", page1, wide, async (page, api) => {
  await until(page, says("Es geht keine Antwort mehr raus."));
  await click(page, "Ändern");
  await until(page, `${field("Text")}?.value === "Bis Januar!" && ${field("Bis")}.value === ""`);
  await click(page, "Einschalten");
  await until(page, says("Eingeschaltet, ohne Ende"));
  const { until: _, ...again } = reply;
  assert.deepEqual(api.rules.of(1).reply, again);
  assert.equal(await ask(page, "!!folders()?.querySelector('[data-away]')"), false);
}, { sieve: { reply: { ...reply, until: "2026-12-01T08:00:00.000Z" } } });

inBrowser("both the rules of another program and those from here can count", page1, wide, async (page, api) => {
  await until(page, says("mit seinem Skript „filters“"));
  assert.equal(await ask(page, "!!button('Neue Regel')"), false);
  await click(page, "Beide anwenden");
  await until(page, says("Nach diesen Regeln gelten die eines anderen Programms, mit seinem Skript „filters“."));
  assert.equal(api.rules.of(1).include, "filters");
  await click(page, "Nicht mehr anwenden");
  await until(page, `${dialog}?.innerText.includes("Es bleibt auf dem Mailserver")`);
  await inDialog(page, "Nicht mehr anwenden");
  await until(page, `${says("filters", false)} && button("Neue Regel")`);
  assert.equal(api.rules.of(1).include, "");
}, { sieve: { otherScript: "filters" } });

inBrowser("the rules of another program are replaced only if the user says so", page1, phone, async (page, api) => {
  await click(page, "Nur Regeln von hier");
  await until(page, `${shown} === "one,two,three"`);
  assert.equal(puts(api)[0].replaceOther, true);
  assert.ok(!("replaceByHand" in puts(api)[0]));
}, { sieve: { otherScript: "filters", rules, lacks: ["include"] } });

inBrowser("what was changed by hand is shown, and replaced only after a question", page1, wide, async (page, api) => {
  await until(page, `${says("außerhalb von Scrinium")} && ${says("Von vorher kennt Scrinium 3 Regeln.")}`);
  await ask(page, "document.querySelector('main summary').click()");
  await until(page, says('fileinto "Travel"'));
  await click(page, "Dahin zurück");
  await until(page, `${dialog}?.innerText.includes("Die Änderungen dort gehen verloren.")`);
  await inDialog(page, "Abbrechen");
  await until(page, `!${dialog}`);
  assert.equal(puts(api).length, 0);
  await click(page, "Dahin zurück");
  await inDialog(page, "Dahin zurück");
  await until(page, `${shown} === "one,two,three"`);
  assert.equal(puts(api)[0].replaceByHand, true);
}, { sieve: { rules, changedByHand: true } });

inBrowser("changed by hand, and another program: two questions", page1, wide, async (page, api) => {
  await click(page, "Dahin zurück");
  await inDialog(page, "Dahin zurück");
  await until(page, says("mit seinem Skript „filters“"));
  assert.equal(puts(api).length, 0);
  await click(page, "Beide anwenden");
  await until(page, `${shown} === "one,two,three"`);
  assert.equal(puts(api)[0].replaceByHand, true);
  assert.equal(puts(api)[0].include, "filters");
}, { sieve: { rules, changedByHand: true, otherScript: "filters" } });

inBrowser("rules that nothing uses can be used again", page1, wide, async (page, api) => {
  await until(page, says("Der Mailserver wendet diese Regeln"));
  await click(page, "Wieder anwenden");
  await until(page, says("Der Mailserver wendet diese Regeln", false));
  assert.ok(api.rules.of(1).active);
}, { sieve: { rules, inactive: true } });

inBrowser("a server without rules says so, and can be asked again", page1, wide, async (page, api) => {
  await until(page, says("Dieser Mailserver hat keine Regeln, die Scrinium ändern kann."));
  await click(page, "Noch einmal versuchen");
  await happens(() => api.asked.filter((a) => a === "GET /accounts/1/rules").length === 2);
}, { sieve: { noRules: [{ code: "rulesUnsupported", text: "This mail server does not have rules that Scrinium can change." }] } });

inBrowser("only what the server can do is offered", page1, wide, async (page) => {
  await click(page, "Neue Regel");
  await until(page, labelled("Bedingung 1"));
  assert.ok(!(await ask(page, `[...${labelled("Bedingung 1")}.options].map((o) => o.value)`)).includes("attachment"));
  assert.equal(await ask(page, `!!${field("Wohin damit")}`), false);
  await click(page, "Abbrechen");
  await click(page, "Abwesenheitsantwort schreiben");
  await until(page, says("Vergiss nicht, sie wieder auszuschalten."));
  assert.equal(await ask(page, `!!${field("Bis")}`), false);
}, { sieve: { lacks: ["attachments", "move", "period"] } });

inBrowser("an account that is only read has no rules", page1, wide, async (page, api) => {
  await until(page, says("Deshalb ändert Scrinium dort keine Regeln."));
  assert.ok(!api.asked.some((a) => a.includes("/rules")));
  await click(page, "Zurück zu den Konten");
  await until(page, entry("/settings/accounts/2/rules"));
  assert.equal(await ask(page, `!!${entry(page1)}`), false);
}, { readOnly: [1] });

inBrowser("deleting an account says that its rules go on", "/settings/accounts", wide, async (page) => {
  await click(page, "Konto löschen");
  await until(page, says("arbeiten auf dem Mailserver weiter"));
}, { sieve: { rules } });

inBrowser("the server for rules can be another one, and as usual again", "/settings/accounts/1", wide, async (page, api) => {
  await until(page, `document.querySelector("main details summary")?.innerText === "Server für Regeln (ManageSieve)"`);
  const inside = (n) => `document.querySelectorAll("main details :is(input, select)")[${n}]`;
  await ask(page, "document.querySelector('main details summary').click()");
  await fill(page, inside(0), "sieve.example.org");
  await fill(page, inside(1), "2000");
  // The password would go to another server.
  await until(page, says("Gib das Passwort noch einmal ein"));
  await type(page, "Passwort", "secret");
  await click(page, "Speichern");
  await until(page, at("/settings/accounts"));
  const [first] = sent(api, "PATCH /accounts/1");
  assert.deepEqual([first.mail.sieveHost, first.mail.sievePort, first.mail.hasRules, first.mail.autoReply], ["sieve.example.org", 2000, undefined, undefined]);
  await click(page, "Personal bearbeiten");
  await until(page, `document.querySelector("main details")?.open`);
  await ask(page, `(${inside(0)}.focus(), ${inside(0)}.select())`);
  await page.press("Delete");
  await ask(page, `(${inside(1)}.focus(), ${inside(1)}.select())`);
  await page.press("Delete");
  await type(page, "Passwort", "secret");
  await click(page, "Speichern");
  await until(page, at("/settings/accounts"));
  const second = sent(api, "PATCH /accounts/1").at(-1);
  assert.deepEqual([second.mail.sieveHost, second.mail.sievePort], ["", 0]);
});

inBrowser("a folder with a new name says if the rules did not follow", "/mailbox/100", wide, async (page) => {
  await until(page, `document.querySelector('[aria-label="Mehr zu Travel"]')`);
  await ask(page, `document.querySelector('[aria-label="Mehr zu Travel"]').click()`);
  await until(page, "document.querySelector('[role=menu]')");
  await ask(page, "[...document.querySelectorAll('[role=menuitem]')].find((i) => i.innerText.trim() === 'Name oder Ort ändern').click()");
  await until(page, `${dialog}?.querySelector("input")`);
  await ask(page, `${dialog}.querySelector("input").select()`);
  await page.type("Reisen");
  await page.press("Enter");
  await until(page, `${notice}?.includes("Der Ordner hat seinen neuen Namen")`);
}, { rulesStay: true });

for (const width of [320, 390, 768, 1440]) {
  inBrowser(`nothing is too small or too wide at ${width} px`, page1, { width, height: 1400 }, async (page) => {
    const fits = async () => {
      assert.deepEqual(await ask(page, tooSmall(width < 768 ? 48 : 44)), []);
      assert.deepEqual(await ask(page, `[document.documentElement.scrollWidth - innerWidth, ...all("main, main div, main ul, main ol").filter((el) => el.scrollWidth > el.clientWidth + 1 && getComputedStyle(el).overflowX !== "hidden").map((el) => el.outerHTML.slice(0, 160))]`), [0]);
    };
    await until(page, "button('Regel 1 bearbeiten')");
    await fits();
    await click(page, "Regel 1 bearbeiten");
    await until(page, field("Wohin damit"));
    await fits();
    await click(page, "Abbrechen");
    await click(page, "Ändern");
    await until(page, field("Bis"));
    await fits();
  }, { sieve: { rules: [rule("x".repeat(200), { folder: "Travel" }, { if: [{ field: "sender", match: "is", text: `${"a".repeat(120)}@example.org` }, { field: "larger", size: 5120 }, { field: "attachment" }] })], reply: { ...reply, text: "y".repeat(300) } } });
}
});
