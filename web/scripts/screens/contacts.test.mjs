// The pages of the contacts. screens.test.mjs runs them, in the same process.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, drawer, happens, inBrowser, phone, press, quiet, tooSmall, until, wide } from "../browser.mjs";
import { field, fill, panel, pick } from "../panel.mjs";

const rows = "document.querySelectorAll('[data-list] li[data-contact]').length > 0";
const names = "all('[data-list] li[data-contact]').map((li) => li.querySelector('button > span:last-child > span').innerText)";
const latest = "all('[data-latest]')";
const status = "document.querySelector('body [role=status].fixed').innerText";
const loaded = (page) => until(page, `${panel}?.querySelector("dl")`);
const row = (id) => `document.querySelector('[data-list] li[data-contact="${id}"] button')`;
/** What the browser has asked for, without "GET /". */
const sent = (api, start) => api.asked.filter((a) => a.startsWith(start)).map((a) => JSON.parse(a.slice(start.length)));

describe("the pages of the contacts", { concurrency: 4 }, () => {
for (const [width, want] of Object.entries({
  390: { rail: false, column: false, bottom: true, menu: true, list: true, floating: true, panel: false },
  768: { rail: true, column: false, bottom: false, menu: true, list: true, floating: false, panel: false },
  1024: { rail: true, column: false, bottom: false, menu: true, list: true, floating: false, panel: false },
  1280: { rail: true, column: true, bottom: false, menu: false, list: true, floating: false, panel: false },
  1440: { rail: true, column: true, bottom: false, menu: false, list: true, floating: false, panel: false },
})) {
  const see = `({
    rail: !!rail(), column: all("nav").some((n) => n.getAttribute("aria-label") === "Adressbücher"), bottom: all("nav").some((n) => n.getAttribute("aria-label") === "Seiten"),
    menu: all("[data-menu]").length === 1, list: all("[data-list]").length === 1, floating: all("[data-floating]").length === 1, panel: all("[data-panel]").length === 1,
  })`;
  const alone = "[all('main, [role=main]').length, all('h1').length, document.documentElement.scrollWidth <= innerWidth].join()";
  const besides = Number(width) >= 1024;
  const onPhone = width === "390";
  inBrowser(`what shows where at ${width} px`, "/contacts", { width: Number(width), height: 844 }, async (page) => {
    await until(page, rows);
    assert.deepEqual(await ask(page, see), want);
    assert.equal(await ask(page, "heading()"), "Kontakte");
    assert.equal(await ask(page, alone), "1,1,true");
    assert.ok(await ask(page, "!!button('Neuer Kontakt')"));
    assert.ok(await ask(page, "document.querySelector('[data-list]').innerText.includes('11 Kontakte')"));

    // Next to the list, in its place, or on all of a phone.
    await ask(page, `${row(1)}.click()`);
    await until(page, `${latest}.length === 5`);
    const open = { ...want, panel: true, list: besides, ...(!besides && { menu: false }), ...(onPhone && { bottom: false, floating: false }) };
    assert.deepEqual(await ask(page, see), open);
    assert.equal(await ask(page, "heading()"), "Anna Bennett");
    assert.equal(await ask(page, alone), "1,1,true");
    assert.equal(await ask(page, `${panel}.tagName`), "MAIN");
    assert.equal(await ask(page, "!!button('Zurück zur Liste')"), !besides);
    const [list, contact] = await ask(page, `[document.querySelector("[data-list]"), ${panel}].map((el) => Math.round(el.getBoundingClientRect().width))`);
    assert.ok(!besides || (contact > 400 && list > 288 && list < 442), `${list} and ${contact}`);
    assert.ok(Number(width) < 1200 || list >= 400, String(list));
    // Two large buttons, only on phones, where deleting is under "more".
    assert.deepEqual(await ask(page, "[!!button('Schreiben'), !!button('Anrufen'), !!button('Löschen'), all('main button').some((b) => b.ariaLabel === 'Mehr')]"), onPhone ? [true, true, false, true] : [false, false, true, false]);

    await click(page, "Kontakt ändern");
    await until(page, `${field("Vorname")}?.value === "Anna"`);
    assert.deepEqual(await ask(page, see), open);
    assert.equal(await ask(page, "heading()"), "Kontakt ändern");
    assert.equal(await ask(page, alone), "1,1,true");
    const save = `all("[data-buttons] button").at(-1).getBoundingClientRect()`;
    assert.ok(await ask(page, `${save}.bottom <= innerHeight && ${save}.height >= 44`));
  });
}

for (const width of [320, 390, 768, 1024, 1200, 1440]) {
  inBrowser(`long names and addresses of contacts do not scroll sideways at ${width} px`, "/contacts", { width, height: 700 }, async (page) => {
    await until(page, rows);
    const fits = async (what) => {
      const out = await ask(page, `[document.documentElement.scrollWidth - innerWidth, ...all("main, [data-list], [data-panel], [data-panel] > div, [data-panel] form > div, header, nav").filter((el) => el.scrollWidth > el.clientWidth + 1).map((el) => el.outerHTML.slice(0, 120))]`);
      assert.deepEqual(out, [0], what);
    };
    await fits("list");
    await ask(page, `${row(1)}.click()`);
    await until(page, `${latest}.length === 5`);
    await fits("contact");
    await click(page, "Kontakt ändern");
    await until(page, `${panel}.querySelector("form")`);
    await fits("form");
  }, { long: true });
}

inBrowser("a contact: addresses and numbers first, then the messages, then the rest", "/contacts/1", wide, async (page) => {
  // The names of the address book and of the accounts come with requests of their own.
  await until(page, `${latest}.length === 5 && ${panel}.innerText.includes("Scrinium · Contacts") && ${latest}[0].querySelector("[title=Personal]")`);
  const text = await ask(page, `${panel}.innerText`);
  const order = ["Anna Bennett", "Architect, Studio North", "Scrinium · Contacts", "anna.bennett@example.org", "+1 202 555 0123", "Letzte Nachrichten", "Christmas with Grandma", "Alle Nachrichten mit anna.bennett@example.org", "4 Linden Street", "https://studio-north.example", "Annie", "14. März 1986", "Brussels sprouts"];
  const places = order.map((what) => text.indexOf(what));
  assert.ok(places.every((at, i) => at >= 0 && (i === 0 || at > places[i - 1])), JSON.stringify(places));
  // Whether it came or went, the subject, the account and the date. Nothing from the trash.
  assert.deepEqual(await ask(page, `${latest}.map((b) => [b.querySelector("[role=img]").getAttribute("aria-label"), b.querySelector("[title] > .sr-only").innerText].join() + ": " + ["span.truncate", "time"].map((s) => b.querySelector(s).innerText).join(" "))`), [
    "Empfangen,Personal: Christmas with Grandma: who is bringing what? 08:15",
    "Gesendet,Personal: Photos from the summer party Di",
    "Empfangen,Personal: Who is coming to the winter market? 15. Dez.",
    "Gesendet,Work: Plans for the renovation 12. Dez.",
    "Empfangen,Personal: Recipe for the apple pie 23. Nov.",
  ]);
  assert.deepEqual(await ask(page, "all('[data-panel] a').map((a) => a.getAttribute('href'))"), ["tel:+12025550147", "tel:+12025550123", "https://studio-north.example", "https://example.org/photos"]);
});

inBrowser("contacts without addresses or without messages", "/contacts/6", phone, async (page) => {
  const see = "[!!button('Schreiben'), !!button('Anrufen'), document.body.innerText.includes('Letzte Nachrichten')]";
  await loaded(page); // only a number
  assert.deepEqual(await ask(page, see), [false, true, false]);
  const go = async (id, name) => {
    await ask(page, `(history.pushState(null, "", "/contacts/${id}"), dispatchEvent(new Event("popstate")))`);
    await until(page, `heading() === "${name}" && ${panel}.querySelector("dl")`);
  };
  await go(10, "Uwe Nowak"); // nothing at all
  assert.deepEqual(await ask(page, see), [false, false, false]);
  await go(7, "Karim Aydın"); // an address, but no messages
  assert.deepEqual(await ask(page, see), [true, false, false]);
  await go(9, "Yew Tree Dental Practice"); // a company
  assert.deepEqual(await ask(page, see), [false, true, false]);
});

inBrowser("without a mail account there are no messages", "/contacts/1", wide, async (page, api) => {
  await loaded(page);
  await until(page, "document.fonts.status === 'loaded'");
  await happens(() => api.asked.includes("GET /contacts/1/messages"));
  await quiet(api);
  assert.equal(await ask(page, "document.body.innerText.includes('Letzte Nachrichten')"), false);
  await click(page, "anna.bennett@example.org");
  await until(page, `${status}.includes("Füge zuerst ein Mailkonto hinzu")`);
}, { accounts: 0 });

for (const [name, size, back] of [["on a computer", wide, (page) => page.press("Escape")], ["on a phone", phone, (page) => click(page, "Zurück zum Kontakt")], ["with the browser", wide, (page) => page.run("history.back()")]]) {
  inBrowser(`back from a message leads to the contact, and from there to the search, ${name}`, "/search", size, async (page) => {
    await until(page, "document.activeElement.type === 'search'");
    await page.type("bennett");
    await until(page, "button('Anna Bennett') && button('Hilda Bennett')");
    await click(page, "Anna Bennett");
    await until(page, `location.pathname === "/contacts/1" && ${latest}.length === 5`);
    await ask(page, `${latest}[1].click()`);
    await until(page, "/^\\/mailbox\\/102\\/m\\//.test(location.pathname) && heading() === 'Photos from the summer party'");
    if (name === "on a computer") {
      // Reading others there does not change where back leads.
      await until(page, "subjects().length > 0");
      await page.press("k");
      await page.press("j");
    }
    await back(page);
    await until(page, `location.pathname === "/contacts/1" && ${latest}.length === 5`);
    await click(page, "Zurück zu den Ergebnissen");
    await until(page, "location.pathname === '/search' && document.querySelector('input[type=search]').value === 'bennett' && button('Hilda Bennett')");
  });
}

inBrowser("all messages with an address, and back", "/contacts/1", wide, async (page) => {
  await click(page, "Alle Nachrichten mit anna.bennett@example.org");
  await until(page, "location.pathname === '/search' && document.querySelector('input[type=search]').value === 'anna.bennett@example.org' && subjects().includes('Autumn break') && subjects().includes('Photos from the summer party')");
  await page.press("Escape");
  await until(page, "location.pathname === '/contacts/1' && heading() === 'Anna Bennett'");
});

inBrowser("new mail reloads the messages, and so does a new address", "/contacts/1", wide, async (page, api) => {
  await until(page, `${latest}.length === 5`);
  const first = `${latest}[0].innerText.split("\\n")[0]`;
  api.messages.push({ ...api.messages[0], id: 5000, subject: "Gerade eben", receivedAt: "2026-12-24T08:00:01.000Z" });
  api.publish("mailbox.changed", { accountId: 1, mailboxId: 100 });
  await until(page, `${first} === "Gerade eben"`);
  api.contacts[0].emails = [{ ...api.contacts[0].emails[0], value: "tom.webb@example.org" }];
  api.publish("contacts.changed", {});
  await until(page, `${first} === "Re: January planning"`);
});

for (const [name, before] of [["with a clipboard", "Object.defineProperty(navigator, 'clipboard', { value: { writeText: async (text) => { window.copied = text; } } });"], ["without HTTPS", "Object.defineProperty(navigator, 'clipboard', { value: undefined }); document.addEventListener('copy', () => { window.copied = document.activeElement.value; });"]]) {
  inBrowser(`copying an address, ${name}`, "/contacts/1", { ...wide, before }, async (page) => {
    await click(page, "bennett@studio-north.example kopieren");
    await until(page, `window.copied === "bennett@studio-north.example" && ${status}.includes("Kopiert: bennett@studio-north.example")`);
    await ask(page, "button('+1 202 555 0123 kopieren').focus()");
    await click(page, "+1 202 555 0123 kopieren");
    await until(page, `window.copied === "+1 202 555 0123" && ${status}.includes("+1 202 555 0123")`);
    // The keyboard goes on from there, and nothing is left behind.
    assert.deepEqual(await ask(page, "[document.activeElement.ariaLabel, document.querySelectorAll('textarea').length]"), ["+1 202 555 0123 kopieren", 0]);
  });
}

inBrowser("writing to an address, and back to the contact", "/contacts/1", wide, async (page, api) => {
  await click(page, "bennett@studio-north.example");
  await until(page, "/^\\/contacts\\/\\d+\\/compose\\//.test(location.pathname)");
  assert.equal(sent(api, "PUT /drafts/1 ")[0].to, "Anna Bennett <bennett@studio-north.example>, ");
  await click(page, "Schließen");
  await until(page, `location.pathname === "/contacts/1" && heading() === "Anna Bennett"`);
});

inBrowser("the two buttons on a phone write to the first address and call the first number", "/contacts/1", phone, async (page, api) => {
  await loaded(page);
  assert.equal(await ask(page, "button('Anrufen').getAttribute('href')"), "tel:+12025550147");
  await click(page, "Schreiben");
  await until(page, "/^\\/contacts\\/\\d+\\/compose\\//.test(location.pathname)");
  assert.equal(sent(api, "PUT /drafts/1 ")[0].to, "Anna Bennett <anna.bennett@example.org>, ");
});

inBrowser("shortcuts of the contacts", "/contacts", wide, async (page) => {
  await until(page, rows);
  const at = (path) => until(page, `location.pathname === "${path}"`);
  await page.press("j");
  await at("/contacts/7"); // Aydın
  await page.press("j");
  await at("/contacts/1");
  await page.press("j");
  await at("/contacts/6");
  await page.press("k");
  await at("/contacts/1");
  await page.press("Escape");
  await at("/contacts");
  await page.press("/");
  await until(page, "document.activeElement.type === 'search'");
  await page.type("benn");
  await until(page, `${names}.join() === "Anna Bennett,Hilda Bennett" && document.querySelector("[data-list]").innerText.includes("2 von 11")`);
  await page.press("Enter"); // opens the first one, and the shortcuts work again
  await at("/contacts/1");
  await page.press("j");
  await at("/contacts/6");
  await page.press("j"); // the last one that matches
  await page.press("/");
  await until(page, "document.activeElement.type === 'search'");
  await page.press("Escape");
  await until(page, `document.querySelector("input[type=search]").value === "" && ${names}.length === 11 && location.pathname === "/contacts/6"`);
  await page.press("c");
  await until(page, `heading() === "Neuer Kontakt" && document.activeElement === ${field("Vorname")}`);
  await page.press("Escape");
  await at("/contacts/6");
  await until(page, "heading() === 'Hilda Bennett'");
  await page.press("?");
  await until(page, "document.querySelector('dialog[open]')?.innerText.includes('Kontakte filtern')");
  await page.press("Escape");
  await until(page, "!document.querySelector('dialog[open]')");
});

for (const [name, size] of Object.entries({ computers: wide, phones: phone })) {
  inBrowser(`the search takes what is typed after a pause, on ${name}`, "/search", size, async (page) => {
    const field = "document.querySelector('input[type=search]')";
    const word = async (text, seen) => {
      await page.type(text);
      await until(page, seen);
      assert.ok(await ask(page, `document.activeElement === ${field}`), text);
    };
    await until(page, `document.activeElement === ${field}`);
    await word("ben", "subjects().length > 0");
    await word("nett", `subjects().length > 0 && ${field}.value === "bennett"`);
    // Nothing, and then something else.
    await ask(page, `${field}.select()`);
    await page.press("Delete");
    await until(page, "subjects().length === 0");
    assert.ok(await ask(page, `document.activeElement === ${field}`));
    await word("autumn", "subjects().includes('Autumn break')");
  });
}

inBrowser("the filter leads to the search for everything, and back", "/contacts/6", wide, async (page) => {
  await until(page, rows);
  assert.equal(await ask(page, "!!button('Überall nach')"), false);
  await page.press("/");
  await page.type("bennett");
  await click(page, "Überall nach „bennett“ suchen");
  await until(page, "location.pathname === '/search' && document.querySelector('input[type=search]').value === 'bennett'");
  await until(page, "subjects().length > 0");
  await page.press("Escape");
  await until(page, "location.pathname === '/contacts/6' && heading() === 'Hilda Bennett'");
});

inBrowser("the order by first or last name", "/contacts", wide, async (page, api) => {
  await until(page, rows);
  assert.equal(await ask(page, `${names}[0]`), "Karim Aydın");
  assert.deepEqual(await ask(page, "[button('Nachname').ariaPressed, button('Vorname').ariaPressed]"), ["true", "false"]);
  await click(page, "Vorname");
  await until(page, `${names}[0] === "Anna Bennett" && button("Vorname").ariaPressed === "true"`);
  await happens(() => sent(api, "PATCH /preferences ").length > 0);
  assert.deepEqual(sent(api, "PATCH /preferences "), [{ contactOrder: "first" }]);
});

inBrowser("a long list draws only what is on screen, and the arrow keys go through it", "/contacts", wide, async (page) => {
  await until(page, rows);
  assert.ok(await ask(page, "document.querySelectorAll('[data-contact]').length < 60 && document.querySelector('[data-contact]').getAttribute('aria-setsize') === '411'"));
  assert.equal(await ask(page, "[...document.querySelectorAll('[data-contact] button')].filter((b) => b.tabIndex === 0).length"), 1);
  await ask(page, `${row(7)}.focus()`);
  const focused = (place) => until(page, `document.activeElement.closest("li")?.getAttribute("aria-posinset") === "${place}"`);
  await page.press("ArrowDown");
  await focused(2);
  await page.press("End");
  await focused(411);
  await page.press("Home");
  await focused(1);
  await page.press("ArrowDown");
  await focused(2);
  await page.press("Enter");
  await until(page, `location.pathname === "/contacts/1" && document.activeElement === ${panel}`);
  await page.press("Escape");
  await focused(2); // where it was in the list
}, { manyContacts: 400 });

inBrowser("back from a contact on a phone leads to the same place in the list", "/contacts", { width: 390, height: 600 }, async (page) => {
  await until(page, rows);
  const scroller = "document.querySelector('[data-list] ul').parentElement";
  await ask(page, `${scroller}.scrollTop = 2400`);
  await until(page, `${row(130)}`);
  await ask(page, `${row(130)}.scrollIntoView({ block: "center" })`);
  const before = await ask(page, `${scroller}.scrollTop`);
  await ask(page, `${row(130)}.click()`);
  await until(page, "location.pathname === '/contacts/130'");
  await click(page, "Zurück zur Liste");
  await until(page, "location.pathname === '/contacts' && document.activeElement.closest('li')?.dataset.contact === '130'");
  assert.equal(await ask(page, `${scroller}.scrollTop`), before);
}, { manyContacts: 100 });

inBrowser("where a contact takes the place of the list, the list follows it", "/contacts", { width: 800, height: 600 }, async (page) => {
  await until(page, rows);
  const inSight = `(() => { const r = document.activeElement.closest("li")?.getBoundingClientRect(); return !!r && r.top >= 0 && r.bottom <= innerHeight + 1; })()`;
  await ask(page, `${row(7)}.click()`);
  await until(page, "location.pathname === '/contacts/7'");
  for (const id of [1, 6, 8, 2, 3, 10, 100, 101, 102, 103, 104, 105, 106]) {
    await page.press("j");
    await until(page, `location.pathname === "/contacts/${id}"`);
  }
  await page.press("Escape");
  await until(page, `location.pathname === "/contacts" && document.activeElement.closest("li")?.dataset.contact === "106" && ${inSight}`);
}, { manyContacts: 100 });

inBrowser("address books: hidden ones, the lock and the dialog", "/contacts", wide, async (page, api) => {
  await until(page, `${names}.includes("Petra Lane")`);
  const column = "all('nav').find((n) => n.getAttribute('aria-label') === 'Adressbücher')";
  assert.equal(await ask(page, `[...${column}.querySelectorAll("[aria-label='nur lesen']")].length`), 1);
  const menu = async (item) => {
    await click(page, "Mehr zu Club");
    await until(page, "document.querySelector('[role=menu]')");
    await ask(page, `[...document.querySelectorAll("[role=menuitem]")].find((i) => i.innerText.trim() === ${JSON.stringify(item)}).click()`);
  };
  await menu("Aus „Alle Kontakte“ weglassen");
  await until(page, `!${names}.includes("Petra Lane") && document.querySelector("[data-list]").innerText.includes("9 Kontakte") && ${column}.innerText.includes("weggelassen")`);
  await happens(() => api.addressBooks[1].hidden);
  // Whoever chooses it sees its contacts all the same.
  await ask(page, `${column}.querySelector("span[title=Club]").closest("button").click()`);
  await until(page, `heading() === "Club" && ${names}.includes("Petra Lane") && document.querySelector("[data-list]").innerText.includes("2 Kontakte")`);
  await ask(page, `${column}.querySelector("button").click()`);
  await until(page, `heading() === "Kontakte" && !${names}.includes("Petra Lane")`);
  await menu("Adressbuch ändern");
  await until(page, "document.querySelector('dialog[open]')?.innerText.includes('Dieses Adressbuch nur lesen')");
  await page.press("Escape");
  await until(page, "!document.querySelector('dialog[open]')");
});

inBrowser("a read-only contact opens, but cannot change", "/contacts/3", phone, async (page) => {
  await loaded(page);
  assert.deepEqual(await ask(page, "[button('Kontakt ändern'), button('Mehr'), button('Schreiben')].map(Boolean)"), [false, false, true]);
  await until(page, `${panel}.querySelectorAll("p [aria-label='nur lesen']").length === 1`);
});

inBrowser("nothing new where all address books are read-only", "/contacts", { width: 1024 }, async (page) => {
  await until(page, rows);
  await until(page, "document.querySelector('[data-list]').innerText.includes('Es gibt kein Adressbuch')");
  assert.equal(await ask(page, "!!button('Neuer Kontakt')"), false);
  await page.press("c");
  await page.press("j");
  await until(page, "location.pathname === '/contacts/7' && heading() === 'Karim Aydın'");
}, { readOnlyBooks: [1, 2] });

inBrowser("without a login, the page says what to do", "/contacts", wide, async (page) => {
  await click(page, "Einstellungen öffnen");
  await until(page, "location.pathname === '/settings/accounts' && heading() === 'Konten'");
}, { login: false });

inBrowser("the drawer with the address books", "/contacts", { width: 1024 }, async (page) => {
  await until(page, rows);
  await press(page, "all('h1 [data-menu]')[0]"); // the title opens it
  await until(page, `${drawer}?.innerText.includes("Club")`);
  await page.press("Escape");
  await until(page, `!${drawer}`);
  await click(page, "Neuer Kontakt"); // in the rail
  await until(page, "!document.querySelector('dialog[open]') && heading() === 'Neuer Kontakt'");
  await page.run("history.back()");
  await until(page, "heading() === 'Kontakte'");
  assert.equal(await ask(page, "!!document.querySelector('dialog[open]')"), false);
});

inBrowser("a new contact, deleting it and undo", "/contacts", phone, async (page, api) => {
  await until(page, rows);
  await click(page, "Neuer Kontakt");
  await until(page, `document.activeElement === ${field("Vorname")}`);
  await page.type("Zoë");
  await fill(page, "Nachname", "Aal");
  await ask(page, `${panel}.querySelector("input[inputmode=email]").focus()`);
  await page.type("zoe@example.org");
  await click(page, "Speichern");
  await until(page, "heading() === 'Zoë Aal' && button('Schreiben')");
  assert.deepEqual(api.contacts.at(-1).emails.map((e) => e.value), ["zoe@example.org"]);
  await click(page, "Mehr");
  await until(page, "document.querySelector('[role=menuitem]')");
  await ask(page, "document.querySelector('[role=menuitem]').click()");
  await until(page, `location.pathname === "/contacts" && ${names}.length > 0 && !${names}.includes("Zoë Aal")`);
  await click(page, "Rückgängig");
  await until(page, `${names}[0] === "Zoë Aal"`);
});

inBrowser("the form only sends what has changed, also another address book", "/contacts/1", wide, async (page, api) => {
  await click(page, "Kontakt ändern");
  await fill(page, "Position", "Site manager");
  await click(page, "Speichern");
  await until(page, `heading() === "Anna Bennett" && ${panel}.innerText.includes("Site manager, Studio North")`);
  assert.deepEqual(sent(api, "PUT /contacts/1 "), [{ title: "Site manager", etag: "1" }]);
  await click(page, "Kontakt ändern");
  await until(page, field("Adressbuch"));
  await pick(page, "Adressbuch", "2");
  await click(page, "Speichern");
  // There it has another address, and back leads to the list.
  await until(page, "location.pathname === '/contacts/501' && heading() === 'Anna Bennett'");
}, { readOnlyBooks: [] });

inBrowser("someone else has changed the contact, or deleted it", "/contacts/1", wide, async (page, api) => {
  await click(page, "Kontakt ändern");
  await fill(page, "Position", "Site manager");
  Object.assign(api.contacts[0], { etag: "7", nickname: "Nana" });
  await click(page, "Speichern");
  await until(page, `${panel}.querySelector("[role=alert]")?.innerText.includes("Nana")`);
  await click(page, "Überschreiben");
  await until(page, `heading() === "Anna Bennett" && ${panel}.innerText.includes("Site manager") && ${panel}.innerText.includes("Nana")`);
  await click(page, "Kontakt ändern");
  await fill(page, "Position", "Chefin");
  api.contacts.splice(0, 1);
  await click(page, "Speichern");
  await until(page, `${panel}.querySelector("[role=alert]")?.innerText.includes("Deine Eingaben sind noch da")`);
});

inBrowser("input that is not saved can come back", "/contacts/1", wide, async (page) => {
  await click(page, "Kontakt ändern");
  await fill(page, "Position", "Site manager");
  await click(page, "Schließen"); // the cross asks, as Escape does
  await until(page, "document.querySelector('dialog[open]')");
  await page.press("Escape");
  await until(page, "!document.querySelector('dialog[open]')");
  await ask(page, `${row(6)}.click()`);
  await until(page, "heading() === 'Hilda Bennett'");
  await click(page, "Weiter bearbeiten");
  await until(page, `heading() === "Kontakt ändern" && ${field("Position")}.value === "Site manager"`);
});

inBrowser("photos in the list and in a contact", "/contacts/1", wide, async (page) => {
  await loaded(page);
  await until(page, `${row(1)}.querySelector("img")?.naturalWidth > 0 && ${panel}.querySelector("img[alt='Foto von Anna Bennett']")?.naturalWidth > 0`);
  assert.equal(await ask(page, `!!${panel}.querySelector("img").closest("[aria-hidden=true]")`), false);
}, { photos: [1] });

/** Makes a picture in the page and chooses it: red, with a blue square in the middle. */
const choosePhoto = async (page, width, height, type = "image/jpeg") => {
  await until(page, "document.querySelector('form input[type=file]')");
  await page.run(`(async () => {
  const canvas = Object.assign(document.createElement("canvas"), { width: ${width}, height: ${height} });
  const c = canvas.getContext("2d");
  const side = Math.min(${width}, ${height});
  c.fillStyle = "#c00"; c.fillRect(0, 0, ${width}, ${height});
  c.fillStyle = "#00c"; c.fillRect((${width} - side) / 2, (${height} - side) / 2, side, side);
  const blob = await new Promise((r) => canvas.toBlob(r, "image/png"));
  const data = new DataTransfer();
  data.items.add(new File([${JSON.stringify(type)} === "image/jpeg" ? await new Promise((r) => canvas.toBlob(r, "image/jpeg")) : ${JSON.stringify(type)} === "image/png" ? blob : "no photo"], "x", { type: ${JSON.stringify(type)} }));
  const input = document.querySelector("form input[type=file]");
  input.files = data.files;
  input.dispatchEvent(new Event("change", { bubbles: true }));
})()`);
};
const portrait = "document.querySelector('form fieldset img')";
const puts = (api) => api.asked.filter((a) => a.startsWith("PUT /contacts/1 ")).map((a) => JSON.parse(a.slice(16)));

for (const size of [wide, phone]) {
  inBrowser(`a photo is chosen, cut and removed at ${size.width} px`, "/contacts/1", size, async (page, api) => {
    await loaded(page);
    await click(page, "Kontakt ändern");
    await until(page, "button('Foto auswählen …')");
    assert.equal(await ask(page, "!!button('Foto entfernen')"), false);
    await choosePhoto(page, 1600, 900);
    await until(page, `${portrait}?.naturalWidth === 512 && ${portrait}.naturalHeight === 512`);
    // Only the middle is left of it.
    const corner = await page.run(`(() => { const c = document.createElement("canvas").getContext("2d"); c.drawImage(${portrait}, 0, 0); return [...c.getImageData(2, 2, 1, 1).data]; })()`);
    assert.ok(corner[0] < 40 && corner[2] > 160, String(corner));
    await click(page, "Speichern");
    await until(page, `${panel}?.querySelector("img[alt='Foto von Anna Bennett']")?.src.includes("#")`);
    const [{ photo, ...rest }] = puts(api);
    assert.deepEqual(rest, { etag: "1" });
    const data = Buffer.from(photo, "base64");
    assert.ok(data.length < 100_000 && data[0] === 0xff && data[1] === 0xd8 && !data.includes("Exif"));
    await click(page, "Kontakt ändern");
    await click(page, "Foto entfernen");
    await until(page, `!${portrait}`);
    await click(page, "Speichern");
    await until(page, `${panel}?.innerText.includes("Anna Bennett") && !${panel}.querySelector("img")`);
    assert.deepEqual(puts(api)[1], { etag: "2", photo: "" });
  });
}

inBrowser("a new contact gets a small photo as it is, and no other file", "/contacts", wide, async (page, api) => {
  await click(page, "Neuer Kontakt");
  await fill(page, "Vorname", "Ada");
  await choosePhoto(page, 60, 40, "image/svg+xml");
  await until(page, "document.querySelector('form [role=alert]')?.innerText.includes('kein Foto')");
  await choosePhoto(page, 60, 40, "image/png");
  await until(page, `${portrait}?.naturalWidth === 40 && !document.querySelector("form [role=alert]")`);
  await click(page, "Speichern");
  await until(page, "heading() === 'Ada'");
  const [created] = api.asked.filter((a) => a.startsWith("POST /contacts ")).map((a) => JSON.parse(a.slice(14)));
  assert.ok(created.photo.startsWith("/9j/"));
});

inBrowser("a photo that was changed on both sides is a decision", "/contacts/1", wide, async (page, api) => {
  await loaded(page);
  await click(page, "Kontakt ändern");
  await choosePhoto(page, 100, 100);
  await until(page, portrait);
  Object.assign(api.contacts[0], { etag: "9", hasPhoto: true });
  await click(page, "Speichern");
  await until(page, "document.querySelector('form').innerText.includes('das neue') && document.querySelector('form').innerText.includes('vorhanden')");
});

inBrowser("the sender of a message leads to the contact", "/m/1001", wide, async (page) => {
  await until(page, "document.body.innerText.includes('Hi everyone')");
  await ask(page, "all('main button').find((b) => b.innerText.startsWith('Anna Bennett')).click()");
  await until(page, "location.pathname === '/contacts/1' && heading() === 'Anna Bennett'");
  await page.run("history.back()");
  await until(page, "location.pathname === '/m/1001'");
});

for (const [name, size, least] of [["computers", wide, 44], ["phones", phone, 48]]) {
  inBrowser(`every target of the contacts is large enough on ${name}`, "/contacts", size, async (page) => {
    await until(page, rows);
    const small = tooSmall(least);
    assert.deepEqual(await ask(page, small), [], "list");
    await ask(page, `${row(1)}.click()`);
    await until(page, `${latest}.length === 5`);
    // Links in the text of a note and to a website stand in a line.
    const links = (found) => found.filter((s) => !s.startsWith("https://"));
    assert.deepEqual(links(await ask(page, small)), [], "contact");
    await ask(page, `${panel}.querySelector("dl").scrollIntoView({ block: "end" })`);
    assert.deepEqual(links(await ask(page, small)), [], "the end of the contact");
    await click(page, "Kontakt ändern");
    await until(page, `${panel}.querySelector("form")`);
    assert.deepEqual(await ask(page, small), [], "form");
  });
}

inBrowser("the keyboard: rail, address books, list, contact", "/contacts/6", wide, async (page) => {
  await until(page, `${rows} && ${panel}.querySelector("dl")`);
  const where = `(() => {
    const el = document.activeElement;
    return rail().contains(el) ? "rail" : el.closest("nav") ? "books" : el.closest("ul[aria-label=Kontakte]") ? "rows" : el.closest("[data-list]") ? "list" : el.role === "separator" ? "line" : el.closest("main") ? "contact" : "elsewhere";
  })()`;
  await ask(page, "(document.activeElement.blur(), document.body.focus(), rail().querySelector('[aria-current]').focus())");
  const steps = [await ask(page, where)];
  for (let i = 0; i < 30 && steps.at(-1) !== "contact"; i++) {
    await page.press("Tab");
    steps.push(await ask(page, where));
  }
  assert.deepEqual(steps.filter((s, i) => s !== steps[i - 1]), ["rail", "books", "list", "rows", "line", "contact"]);
  assert.equal(steps.filter((s) => s === "line").length, 1);
  assert.equal(steps.filter((s) => s === "rows").length, 1);
});
});
