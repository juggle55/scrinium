// Groups of contacts, in a real browser with a made-up API. See browser.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, happens, inBrowser, phone, press, tooSmall, until, wide } from "../browser.mjs";
import { notice } from "../writing.mjs";

const groups = [{ name: "Chor", members: [1, 2, 3, 5], unknown: 2, addresses: ["office@choir.example"] }, { name: "Nachbarn", id: 0, members: [4, 6] }, { name: "Familie", members: [1] }];
const dialog = "[...document.querySelectorAll('dialog[open]:not(:has([data-drawer]))')].at(-1)";
const section = "[...document.querySelectorAll('section')].find((s) => s.ariaLabel === 'Gruppen' && s.checkVisibility())";
const row = (name) => `[...${section}.querySelectorAll("button")].find((b) => b.querySelector("span[title]")?.title === ${JSON.stringify(name)})`;
const rows = `[...${section}.querySelectorAll("button span[title]")].map((s) => s.title).join()`;
const shown = "all('[data-list] li[data-contact]').map((li) => li.dataset.contact).join()";
const inDialog = (page, name) => ask(page, `[...${dialog}.querySelectorAll("button")].find((b) => b.innerText.trim() === ${JSON.stringify(name)}).click()`);
const box = (name) => `[...${dialog}.querySelectorAll("label")].find((l) => l.innerText.trim().startsWith(${JSON.stringify(name)}))?.querySelector("input")`;
const menu = async (page, button, item) => {
  await until(page, `document.querySelector(${JSON.stringify(`button[aria-label="${button}"]`)})`);
  await ask(page, `[...document.querySelectorAll(${JSON.stringify(`button[aria-label="${button}"]`)})].find(visible).click()`);
  await until(page, "document.querySelector('[role=menu]')");
  await ask(page, `[...document.querySelectorAll("[role=menuitem]")].find((i) => i.innerText.trim() === ${JSON.stringify(item)}).click()`);
};
const asked = (api, start) => api.asked.filter((a) => a.startsWith(`${start} `)).map((a) => JSON.parse(a.slice(start.length + 1)));
const id = (api, name) => api.groups.find((g) => g.name === name).id;

describe("groups of contacts", { concurrency: 4 }, () => {
inBrowser("a group shows its contacts, and the way back shows all", "/contacts", wide, async (page) => {
  await until(page, `${section} && ${rows} === "Alle Kontakte,Chor,Familie,Nachbarn"`);
  await until(page, `${shown} !== ""`);
  const all = await ask(page, shown);
  await ask(page, `${row("Chor")}.click()`);
  await until(page, `heading() === "Chor" && ${shown}.split(",").sort().join() === "1,2,3,5"`);
  const text = "document.querySelector('[data-list]').innerText";
  assert.ok((await ask(page, text)).includes("office@choir.example") && (await ask(page, text)).includes("2 Mitglieder haben hier keinen Kontakt."));
  assert.equal(await ask(page, `${row("Chor")}.getAttribute("aria-current")`), "page");
  await ask(page, `${row("Nachbarn")}.click()`);
  await until(page, `heading() === "Nachbarn" && ${text}.includes("Andere Programme schreiben den Namen dieser Gruppe")`);
  // Such a group cannot be renamed or deleted.
  await ask(page, "document.querySelector('[data-list] [aria-label^=\"Mehr zur Gruppe\"]').click()");
  assert.deepEqual(await ask(page, "[...document.querySelectorAll('[role=menuitem]')].map((i) => i.innerText.trim())"), ["Mitglieder ändern"]);
  await page.press("Escape");
  await click(page, "Wieder alle Kontakte zeigen");
  await until(page, `heading() === "Kontakte" && ${shown} === ${JSON.stringify(all)}`);
}, { groups });

for (const size of [wide, phone]) {
  inBrowser(`a group is created, filled, renamed and deleted at ${size.width} px`, "/contacts", size, async (page, api) => {
    const open = async () => {
      if (size === phone) {
        await ask(page, "document.querySelector('[data-menu]').click()");
        await until(page, section);
      }
    };
    await until(page, `${shown} !== ""`);
    await open();
    await click(page, "Neue Gruppe");
    await until(page, `${dialog}?.querySelector("input")`);
    await page.type("Kegeln");
    await page.press("Enter");
    await until(page, `${dialog}?.innerText.includes("Mitglieder von „Kegeln“") && heading() === "Kegeln"`);
    assert.deepEqual(asked(api, "POST /contact-groups"), [{ addressBookId: 1, name: "Kegeln", members: [] }]);
    await until(page, box("Anna Bennett"));
    await ask(page, `(${box("Anna Bennett")}.click(), ${box("Petra Lane")}.click())`);
    await until(page, `${box("Anna Bennett")}.checked && ${box("Petra Lane")}.checked`);
    await happens(() => api.groups.at(-1).members.length === 2);
    // The box finds the rest.
    await ask(page, `${dialog}.querySelector("input[type=search]").focus()`);
    await page.type("webb");
    await until(page, `${dialog}.querySelectorAll("ul label").length === 1`);
    await ask(page, `${box("Tom Webb")}.click()`);
    await happens(() => api.groups.at(-1).members.length === 3);
    await inDialog(page, "Schließen");
    await until(page, `!${dialog} && ${shown}.split(",").length === 3`);

    await menu(page, "Mehr zur Gruppe Kegeln", "Gruppe umbenennen");
    await until(page, `${dialog}?.querySelector("input")?.value === "Kegeln"`);
    await ask(page, `${dialog}.querySelector("input").select()`);
    await page.type("Bowling");
    await page.press("Enter");
    await until(page, `!${dialog} && heading() === "Bowling" && ${shown}.split(",").length === 3`);
    await menu(page, "Mehr zur Gruppe Bowling", "Gruppe löschen");
    await until(page, `${dialog}?.innerText.includes("Ihre Kontakte bleiben.")`);
    await inDialog(page, "Gruppe löschen");
    await until(page, `heading() === "Kontakte" && ${notice}?.includes("Gruppe „Bowling“ gelöscht")`);
    await click(page, "Rückgängig");
    await until(page, `${notice}?.includes("Die Gruppe ist wieder da.") && heading() === "Bowling"`);
  });
}

inBrowser("the groups of a contact are shown and changed there", "/contacts/1", wide, async (page, api) => {
  const own = "[...document.querySelectorAll('[data-panel] dt')].find((d) => d.innerText === 'Gruppen')?.nextElementSibling?.innerText.split(/\\s*\\n\\s*/).join()";
  await until(page, `${own} === "Chor,Familie"`);
  await click(page, "Gruppen ändern");
  await until(page, `${dialog}?.innerText.includes("Gruppen von Anna Bennett")`);
  await ask(page, `(${box("Chor")}.click(), ${box("Nachbarn")}.click())`);
  await happens(() => !api.groups[0].members.includes(1) && api.groups[1].members.includes(1));
  assert.deepEqual(asked(api, `PUT /contact-groups/${id(api, "Chor")}`), [{ remove: [1] }]);
  assert.deepEqual(asked(api, "PUT /contacts/1/category"), [{ name: "Nachbarn", member: true }]);
  await inDialog(page, "Schließen");
  await until(page, `${own} === "Familie,Nachbarn"`);
  await ask(page, "[...document.querySelectorAll('[data-panel] dd button')].find((b) => b.innerText === 'Familie').click()");
  await until(page, `location.pathname === "/contacts" && heading() === "Familie" && ${shown} === "1"`);
}, { groups });

inBrowser("members without a contact are removed only after a question", "/contacts", wide, async (page, api) => {
  await until(page, row("Chor"));
  await ask(page, `${row("Chor")}.click()`);
  await until(page, "heading() === 'Chor'");
  await menu(page, "Mehr zur Gruppe Chor", "Mitglieder ohne Kontakt entfernen");
  await until(page, `${dialog}?.innerText.includes("Wenn ein anderes Programm Kontakte für sie hat")`);
  await inDialog(page, "Mitglieder ohne Kontakt entfernen");
  await until(page, "!document.querySelector('[data-list]').innerText.includes('keinen Kontakt')");
  assert.deepEqual(asked(api, `PUT /contact-groups/${id(api, "Chor")}`), [{ forgetUnknown: true }]);
}, { groups });

inBrowser("a message to a group goes to one address of each", "/contacts", wide, async (page, api) => {
  await until(page, row("Chor"));
  await ask(page, `${row("Chor")}.click()`);
  await click(page, "An die Gruppe schreiben");
  await until(page, "document.querySelector('[data-compose] input[role=combobox]')?.value.includes('office@choir.example')");
  const to = await ask(page, "document.querySelector('[data-compose] input[role=combobox]').value");
  const people = to.split(", ").filter(Boolean);
  const reachable = [1, 2, 3, 5].filter((c) => api.contacts.find((x) => x.id === c).emails.length > 0).length;
  assert.equal(people.length, reachable + 1);
  assert.ok(people.some((p) => p === "Anna Bennett <anna.bennett@example.org>"));
}, { groups });

const field = (name) => `document.querySelector('[data-compose] input[role=combobox][aria-label="${name}"]')`;
const options = "[...document.querySelectorAll('[role=option]')].map((o) => o.innerText.replace(/\\s+/g, ' ').trim())";
inBrowser("while writing, a group is suggested, and becomes its people", "/mailbox/100", wide, async (page) => {
  await click(page, "Neue Nachricht");
  await until(page, field("An"));
  await ask(page, `${field("An")}.focus()`);
  await page.type("anna.bennett@example.org, cho");
  await until(page, `${options}[0]?.startsWith("Chor Gruppe mit 5 Kontakten")`);
  await page.press("Enter");
  await until(page, `${field("An")}.value.includes("office@choir.example")`);
  const value = await ask(page, `${field("An")}.value`);
  assert.equal(value.split("anna.bennett@example.org").length, 2); // who is there already does not come twice
  assert.ok(value.startsWith("anna.bennett@example.org, ") && value.endsWith("office@choir.example, ") && !value.includes("cho,"), value);
}, { groups });

inBrowser("people of a large group see each other only if the user says so", "/mailbox/100", phone, async (page) => {
  await click(page, "Schreiben");
  await until(page, field("An"));
  for (const [answer, goes] of [["Nein, in Bcc setzen", "Bcc"], ["Ja, alle sehen alle Adressen", "An"]]) {
    await ask(page, `${field("An")}.focus()`);
    await page.type("vie");
    await until(page, `${options}[0]?.startsWith("Viele")`);
    await press(page, "document.querySelector('[role=option]')");
    await until(page, `${dialog}?.innerText.includes("Sollen diese 25 Personen einander sehen?")`);
    await inDialog(page, answer);
    await until(page, `${field(goes)}?.value.split(", ").length === 26`);
    assert.equal(await ask(page, `${field("An")}.value`) === "", goes === "Bcc");
  }
}, { groups: [{ name: "Viele", addresses: Array.from({ length: 25 }, (_, i) => `p${i}@example.org`) }] });

inBrowser("a group is invited to an event", "/calendar", wide, async (page) => {
  await click(page, "Neuer Termin");
  const add = "document.querySelector('form input[role=combobox]')";
  await until(page, add);
  await ask(page, `(${add}.scrollIntoView(), ${add}.focus())`);
  await page.type("famil");
  await until(page, `${options}[0]?.startsWith("Familie")`);
  await page.press("Enter");
  await until(page, `document.querySelector("form").innerText.includes("anna.bennett@example.org") && ${add}.value === ""`);
}, { groups });

inBrowser("nobody to write to, and a server that does not answer", "/contacts", wide, async (page, api) => {
  await until(page, row("Leer"));
  await ask(page, `${row("Leer")}.click()`);
  await until(page, "document.querySelector('[data-list]').innerText.includes('In dieser Gruppe ist noch niemand.')");
  assert.equal(await ask(page, "!!button('An die Gruppe schreiben')"), false);
  await menu(page, "Mehr zur Gruppe Leer", "Mitglieder ändern");
  await until(page, box("Anna Bennett"));
  await ask(page, `${box("Anna Bennett")}.click()`);
  await until(page, `${notice}?.includes("Das hat nicht geklappt") && !${box("Anna Bennett")}.checked`);
  assert.deepEqual(api.groups[0].members, []);
}, { groups: [{ name: "Leer" }], failing: ["PUT /contact-groups/701"] });

inBrowser("what can only be read offers no change", "/contacts", wide, async (page) => {
  await until(page, row("Verein"));
  await ask(page, `${row("Verein")}.click()`);
  await until(page, "heading() === 'Verein' && button('An die Gruppe schreiben')");
  assert.equal(await ask(page, "!!document.querySelector('[aria-label^=\"Mehr zur Gruppe\"]')"), false);
}, { groups: [{ name: "Verein", addressBookId: 2, members: [1] }] });

for (const width of [320, 390, 768, 1280]) {
  inBrowser(`long names fit, and nothing is too small at ${width} px`, "/contacts/1", { width, height: 900 }, async (page) => {
    const fits = async (what) => {
      if (!(await ask(page, `!!${dialog}`))) { // it covers everything else
        // Links to websites are texts in the details.
        assert.deepEqual((await ask(page, tooSmall(width < 768 ? 48 : 44))).filter((b) => !b.startsWith("https:")), [], what);
      }
      assert.deepEqual(await ask(page, `[document.documentElement.scrollWidth - innerWidth, ...all("main, main div, nav, dialog[open] ul, dialog[open] form").filter((el) => el.scrollWidth > el.clientWidth + 1 && !el.querySelector("[data-panel] ul[class*='-mx-']") && !/hidden|auto/.test(getComputedStyle(el).overflowX)).map((el) => el.outerHTML.slice(0, 160))]`), [0], what);
    };
    await until(page, "button('Gruppen ändern')");
    await ask(page, "button('Gruppen ändern').scrollIntoView()");
    await fits("contact");
    await click(page, "Gruppen ändern");
    await until(page, dialog);
    await fits("groups of a contact");
    await inDialog(page, "Schließen");
    await until(page, `!${dialog}`);
    await ask(page, "[...document.querySelectorAll('[data-panel] dd button')].find((b) => b.innerText.startsWith('xxx')).click()");
    await until(page, "heading().startsWith('xxx') && button('An die Gruppe schreiben')");
    await fits("list");
    await ask(page, "[...document.querySelectorAll('[data-list] [aria-label^=\"Mehr zur Gruppe\"]')].find(visible).click()");
    await ask(page, "[...document.querySelectorAll('[role=menuitem]')][0].click()");
    await until(page, box("Anna Bennett"));
    await fits("members");
  }, { groups: [{ name: "x".repeat(80), members: [1, 2], addresses: [`${"a".repeat(70)}@example.org`] }, { name: "y y y y ".repeat(20), members: [1] }] });
}
});
