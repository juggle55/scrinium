// Dragging messages onto folders and contacts onto address books and groups, with the mouse of a real browser, or a
// finger, and a made-up API. See browser.mjs. What is taken where is tested in drop.test.ts.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, carry, drawer, happens, inBrowser, letGo, phone, pickUp, until, wide } from "../browser.mjs";
import { at, sent } from "../settings.mjs";
import { notice } from "../writing.mjs";

const rows = "document.querySelectorAll('[data-list] li[data-message]').length > 0";
const message = (id) => `document.querySelector('[data-list] li[data-message="${id}"]')`;
const gone = (...ids) => ids.map((id) => `!${message(id)}`).join(" && ");
const check = (page, id) => ask(page, `${message(id)}.querySelector("input").click()`);
const chosen = "all('[data-list] li[data-message] input:checked').map((i) => i.closest('li').dataset.message).join()";
/** A row of the column or the drawer: in a section, and maybe in one of its groups. */
const nav = `(${drawer} ?? document).querySelectorAll("section")`;
const folder = (name, group) =>
  `[...${group ? `[...document.querySelectorAll("nav [role=group]")].find((g) => g.ariaLabel === "${group}" && visible(g))` : `[...${nav}].find((s) => s.ariaLabel === "Alle Konten" && visible(s))`}.querySelectorAll("span[title]")].find((s) => s.title === "${name}").closest(".group\\\\/row")`;
const account = (name) => `[...document.querySelectorAll("nav [role=group]")].find((g) => g.ariaLabel === "${name}" && visible(g)).firstElementChild`;
const lit = "all('[data-over]').map((r) => r.querySelector('span[title]').title).join()";
const actions = (api) => sent(api, "POST /messages/actions");
/** The page shows a change before the server has heard of it. */
const last = async (api, wanted) => {
  await happens(() => JSON.stringify(actions(api).at(-1)?.ids) === JSON.stringify(wanted.at(-1).ids) && actions(api).at(-1).action === wanted.at(-1).action);
  assert.deepEqual(actions(api).slice(-wanted.length), wanted);
};
const undo = (page) => ask(page, "[...document.querySelectorAll('[role=status].fixed button')].find((b) => b.innerText === 'Rückgängig').click()");
/** The first messages of one's own account, which begin in the folders 100 to 106. */
const first = (page, n, mailbox = 100) => ask(page, `Promise.resolve(all("[data-list] li[data-message]").slice(0, ${n}).map((li) => Number(li.dataset.message)))`, mailbox);

const contact = (id) => `document.querySelector('[data-list] li[data-contact="${id}"]')`;
const cell = (part, name) => `[...document.querySelectorAll("section")].find((s) => s.ariaLabel === "${part}" && visible(s)).querySelector('span[title="${name}"]').closest(".group\\\\/row")`;

describe("dragging", { concurrency: 4 }, () => {
/** Waits until a list does not scroll any more: it goes on for a moment after the finger has left its edge, and what is measured then is wrong. */
const atRest = async (page, list) => {
  for (let was, now; was === undefined || was !== now; ) {
    was = now;
    await new Promise((resolve) => setTimeout(resolve, 200));
    now = await ask(page, `${list}.scrollTop`);
  }
};
inBrowser("a message onto a folder, and back", "/mailbox/100", { ...wide, height: 1000 }, async (page, api) => {
  await until(page, rows);
  const [one, two] = await first(page, 2);
  const path = await ask(page, "location.pathname");
  await pickUp(page, message(one));
  await carry(page, folder("Bills", "Personal"));
  await until(page, `${lit} === "Bills"`);
  // Its own folder does not take it, and neither does anything of another account or what is no folder.
  for (const no of [folder("Posteingang", "Personal"), folder("Entwürfe"), folder("Gesendet"), account("Work"), account("Personal")]) {
    await carry(page, no);
    await until(page, `${lit} === ""`);
    await carry(page, folder("Bills", "Personal"));
    await until(page, `${lit} === "Bills"`);
  }
  await letGo(page, folder("Bills", "Personal"));
  await until(page, `${gone(one)} && ${lit} === "" && ${notice}?.startsWith("Nachricht nach „Bills“ verschoben")`);
  await last(api, [{ ids: [one], action: "move", mailboxId: 150 }]);
  assert.equal(await ask(page, "location.pathname"), path); // it was no click
  await undo(page);
  await until(page, `${message(one)} && ${message(two)} && ${notice}?.startsWith("Nachricht zurück")`);
  await last(api, [{ ids: [one], action: "move", mailboxId: 100 }]);
});

inBrowser("a selection goes together, and any other message alone", "/mailbox/100", wide, async (page, api) => {
  await until(page, rows);
  const [one, two, three, four] = await first(page, 4);
  await check(page, one);
  await check(page, three);
  await pickUp(page, message(two));
  assert.equal(await ask(page, chosen), `${one},${three}`);
  await carry(page, folder("Papierkorb", "Personal"));
  await letGo(page, folder("Papierkorb", "Personal"));
  await until(page, `${gone(two)} && ${notice}?.startsWith("Nachricht in den Papierkorb")`);
  assert.equal(await ask(page, chosen), `${one},${three}`);
  await pickUp(page, message(three));
  await carry(page, folder("Spam", "Personal"));
  await letGo(page, folder("Spam", "Personal"));
  await until(page, `${gone(one, three)} && ${message(four)} && ${chosen} === "" && ${notice}?.startsWith("2 Nachrichten")`);
  await last(api, [{ ids: [two], action: "trash" }, { ids: [one, three], action: "junk" }]);
});

inBrowser("the open message goes, and the next one opens", "/mailbox/100", wide, async (page) => {
  await until(page, rows);
  const [one, two] = await first(page, 2);
  await ask(page, `${message(one)}.querySelector("button").click()`);
  await until(page, at(`/mailbox/100/m/${one}`));
  await pickUp(page, message(one));
  await carry(page, folder("Archiv"));
  await letGo(page, folder("Archiv"));
  await until(page, `${gone(one)} && ${at(`/mailbox/100/m/${two}`)}`);
});

inBrowser("messages of several accounts go to the folders of their own", "/", { ...wide, height: 1000 }, async (page, api) => {
  await until(page, rows);
  const accounts = await ask(page, "fetch('/api/v1/views/inbox?limit=20').then((r) => r.json()).then((p) => p.messages.map((m) => [m.accountId, m.id]))");
  const of = (n) => accounts.find(([a]) => a === n)[1];
  const some = [of(1), of(2)];
  for (const id of some) {
    await check(page, id);
  }
  await pickUp(page, message(some[0]));
  await carry(page, folder("Bills", "Personal"));
  await until(page, `${lit} === ""`);
  await carry(page, folder("Markiert"));
  await until(page, `${lit} === "Markiert"`);
  await letGo(page, folder("Markiert"));
  await until(page, `${notice}?.includes("markiert") && ${chosen}.split(",").length === 2`); // they stay where they are
  await happens(() => actions(api)[0]?.action === "flag");
  await pickUp(page, message(some[0]));
  await carry(page, folder("Archiv"));
  await letGo(page, folder("Archiv"));
  await until(page, `${gone(...some)} && ${notice}?.startsWith("2 Nachrichten archiviert")`);

  // Back into the inbox of each, with one notice.
  await ask(page, `${folder("Archiv")}.querySelector("button").click()`);
  await until(page, `${at("/all/archive")} && ${some.map(message).join(" && ")}`);
  for (const id of some) {
    await check(page, id);
  }
  await pickUp(page, message(some[1]));
  await carry(page, folder("Posteingänge"));
  await letGo(page, folder("Posteingänge"));
  await until(page, `${gone(...some)} && ${notice}?.startsWith("2 Nachrichten nach „Posteingang“ verschoben")`);
  await happens(() => actions(api).filter((a) => a.action === "move").length === 2);
  assert.deepEqual(actions(api).slice(-2).map((a) => [a.ids.length, a.mailboxId]).sort(), [[1, 100], [1, 200]]);
  await undo(page);
  await until(page, some.map(message).join(" && "));
});

inBrowser("a question of one account goes on with its own folder", "/all/archive", { ...wide, height: 1000 }, async (page, api) => {
  // The server of the second account would remove other messages, too.
  await ask(page, `(() => {
    const real = window.fetch;
    window.fetch = async (url, options) => {
      const body = options?.body && JSON.parse(options.body);
      return body?.mailboxId === 200 && !body.allowExpunge
        ? new Response(JSON.stringify({ results: body.ids.map((id) => ({ id, ok: false, code: "othersDeleted", error: [{ code: "othersDeleted", text: "2 others", values: ["2"] }] })) }), { headers: { "Content-Type": "application/json" } })
        : real(url, options);
    };
  })()`);
  const [one, two] = await ask(page, `fetch("/api/v1/views/inbox?limit=20").then((r) => r.json()).then(async ({ messages: all }) => {
    const ids = [1, 2].map((a) => all.find((m) => m.accountId === a).id);
    await fetch("/api/v1/messages/actions", { method: "POST", headers: { "Content-Type": "application/json", "X-Requested-With": "scrinium" }, body: JSON.stringify({ ids, action: "archive" }) });
    return ids;
  })`);
  await until(page, `${message(one)} && ${message(two)}`);
  await check(page, one);
  await check(page, two);
  await pickUp(page, message(one));
  await carry(page, folder("Posteingänge"));
  await letGo(page, folder("Posteingänge"));
  await until(page, `document.querySelector("dialog[open]")?.innerText.includes("andere Nachrichten entfernen") && ${gone(one)} && ${message(two)}`);
  await ask(page, "[...document.querySelectorAll('dialog[open] button')].find((b) => b.innerText === 'Fortfahren').click()");
  await until(page, gone(one, two));
  await last(api, [{ ids: [one], action: "move", mailboxId: 100 }, { ids: [two], action: "move", mailboxId: 200, allowExpunge: true }]);
});

inBrowser("an account without an archive is asked for one", "/mailbox/300", wide, async (page, api) => {
  await until(page, rows);
  const [one] = await first(page, 1);
  await pickUp(page, message(one));
  await carry(page, folder("Archiv"));
  await letGo(page, folder("Archiv"));
  await until(page, "document.querySelector('dialog[open]')?.innerText.includes('Club')");
  await last(api, [{ ids: [one], action: "archive" }]);
});

inBrowser("Escape cancels", "/mailbox/100", wide, async (page, api) => {
  await until(page, rows);
  const [one] = await first(page, 1);
  await pickUp(page, message(one));
  await until(page, "!document.querySelector('[data-dragged]')"); // the browser has its picture
  await carry(page, folder("Bills", "Personal"));
  await until(page, `${lit} === "Bills"`);
  await page.cancelDrag();
  await until(page, `${lit} === ""`);
  await letGo(page, folder("Bills", "Personal"));
  await carry(page, folder("Archiv"));
  assert.deepEqual(await ask(page, `[!!${message(one)}, ${lit}]`), [true, ""]);
  assert.deepEqual(actions(api), []);
});

inBrowser("resting on a closed account opens it, and near the end the column scrolls", "/mailbox/200", { ...wide, height: 520 }, async (page, api) => {
  await until(page, rows);
  const [one] = await first(page, 1);
  const open = (name) => ask(page, `${account(name)}.querySelector("[aria-expanded]").ariaExpanded`);
  assert.equal(await open("Work"), "false");
  const column = "document.querySelector('[data-column]')";
  await ask(page, `${account("Work")}.scrollIntoView({ block: "center" })`);
  await pickUp(page, message(one));
  await carry(page, account("Work"));
  await until(page, `${account("Work")}.querySelector("[aria-expanded]").ariaExpanded === "true"`);
  await ask(page, `${column}.scrollTo(0, 0)`);
  const { x, bottom } = await ask(page, `(({ x, bottom }) => ({ x, bottom }))(${column}.getBoundingClientRect())`);
  await page.mouse(["move", x + 60, bottom - 22], ["move", x + 60, bottom - 20]);
  await until(page, `${column}.scrollTop >= ${column}.scrollHeight - ${column}.clientHeight - 2`);
  await page.mouse(["move", x + 60, 40], ["move", x + 60, 30]);
  await until(page, `${column}.scrollTop === 0`);
  // Away from the edge first, or it would go on scrolling, and the folder would not be where it was.
  await page.mouse(["move", x + 60, 250], ["move", x + 60, 255]);
  await atRest(page, column);
  await ask(page, `${folder("Papierkorb", "Work")}.scrollIntoView({ block: "center" })`);
  await carry(page, folder("Papierkorb", "Work"));
  await until(page, `${lit} === "Papierkorb"`);
  await letGo(page, folder("Papierkorb", "Work"));
  await until(page, gone(one));
  await last(api, [{ ids: [one], action: "trash" }]);
});

for (const [what, options, group, name, takes] of [
  ["a read-only account gives nothing", { readOnly: [1] }, undefined, "Archiv", ""],
  ["one that may be written to takes what is in it", { sharedMail: true }, "Choir office, geteilt von anna", "Papierkorb", "Papierkorb"],
]) {
  inBrowser(what, options.sharedMail ? "/mailbox/800" : "/mailbox/100", { ...wide, height: 1300 }, async (page) => {
    await until(page, rows);
    const [one] = await first(page, 1);
    if (group) {
      await ask(page, `${account(group)}.querySelector("[aria-expanded=false]")?.click()`);
      await until(page, folder(name, group));
    }
    await pickUp(page, message(one));
    await carry(page, folder(name, group));
    await until(page, `${lit} === "${takes}"`);
    if (group) {
      await carry(page, folder("Bills", "Personal"));
      await until(page, `${lit} === ""`);
    }
    await page.cancelDrag();
  }, options);
}

for (const width of [820, 1100]) {
  inBrowser(`where the folders have no column, the title opens them, at ${width} px`, "/mailbox/100", { width, height: 1000 }, async (page, api) => {
    await until(page, rows);
    const [one, two, three] = await first(page, 3);
    const steps = await ask(page, "history.length");
    const title = "all('[data-list] [data-menu]')[0]";
    await pickUp(page, message(one));
    await carry(page, title);
    await until(page, drawer);
    await carry(page, folder("Bills", "Personal"));
    await until(page, `${lit} === "Bills"`);
    await letGo(page, folder("Bills", "Personal"));
    await until(page, `!${drawer} && ${gone(one)} && ${at("/mailbox/100")}`);
    // The open one goes, too, and going back does not lead to it.
    await ask(page, `${message(two)}.querySelector("button").click()`);
    await until(page, at(`/mailbox/100/m/${two}`));
    await pickUp(page, message(two));
    await carry(page, title);
    await until(page, drawer);
    await carry(page, folder("Archiv"));
    await letGo(page, folder("Archiv"));
    await until(page, `!${drawer} && ${gone(two)} && ${at(`/mailbox/100/m/${three}`)}`);
    await ask(page, "history.back()");
    await until(page, at("/mailbox/100"));
    assert.ok((await ask(page, "history.length")) <= steps + 2);
    // Without a drop, it closes again.
    await pickUp(page, message(three));
    await carry(page, title);
    await until(page, drawer);
    await page.cancelDrag();
    await until(page, `!${drawer}`);
    await happens(() => actions(api).length === 2);
  });
}

inBrowser("something put on Later comes back at a time", "/mailbox/100", { ...wide, height: 1000 }, async (page, api) => {
  await until(page, rows);
  const [one] = await first(page, 1);
  await pickUp(page, message(one));
  const later = folder("Später");
  await carry(page, later);
  await until(page, `${lit} === "Später"`);
  await letGo(page, later);
  await until(page, "document.querySelector('dialog[open]')?.innerText.includes('Morgen')");
  assert.ok(await ask(page, `!!${message(one)}`)); // until it is known when
  await ask(page, "[...document.querySelectorAll('dialog[open] button')].find((b) => b.innerText.includes('Morgen')).click()");
  await until(page, gone(one));
  await happens(() => sent(api, "POST /later").some(({ ids }) => ids.join() === String(one)));
}, { later: true });

// --- with a finger --------------------------------------------------------------

const lifted = "document.querySelector('[data-dragged]')";
const middle = (page, element) => ask(page, `(() => { const r = (${element}).getBoundingClientRect(); return [r.x + r.width / 2, r.y + r.height / 2]; })()`);
/** Holds something until it is lifted. */
const lift = async (page, element) => {
  const place = await middle(page, element);
  await page.fingers([place]);
  await until(page, lifted);
  return place;
};
/** Moves the finger there, and stays. */
const over = async (page, element) => page.fingers([await middle(page, element)]);

inBrowser("on a phone, the folders open as soon as a held message moves", "/mailbox/100", phone, async (page, api) => {
  await until(page, rows);
  const [one, two, three] = await first(page, 3);
  const steps = await ask(page, "history.length");
  const [x, y] = await lift(page, message(two));
  assert.equal(await ask(page, `!!${drawer}`), false);
  await page.fingers([[x + 6, y + 20]]);
  await until(page, drawer);
  await over(page, folder("Bills", "Personal"));
  await until(page, `${lit} === "Bills" && ${lifted}.closest("dialog[open]")`);
  // What takes nothing does not light up, and a finger that rests lets nothing go dark.
  await over(page, account("Personal"));
  await until(page, `${lit} === ""`);
  await over(page, folder("Bills", "Personal"));
  await until(page, `${lit} === "Bills"`);
  await page.fingers([]);
  await until(page, `!${drawer} && !${lifted} && ${gone(two)} && ${message(one)} && ${at("/mailbox/100")} && ${notice}?.startsWith("Nachricht nach „Bills“ verschoben")`);
  await last(api, [{ ids: [two], action: "move", mailboxId: 150 }]);
  assert.ok((await ask(page, "history.length")) <= steps + 1);
  await undo(page);
  await until(page, message(two));

  // Let go where nothing takes it, all is as it was.
  await lift(page, message(three));
  await page.fingers([[x, y + 100]]);
  await until(page, drawer);
  await page.fingers([[380, 500]]);
  await page.fingers([]);
  await until(page, `!${drawer} && !${lifted} && ${message(three)} && !document.querySelector("[data-lifted]")`);
  assert.equal(actions(api).length, 2);
});

inBrowser("on a phone, a closed account opens under a finger that rests, and the drawer scrolls along", "/mailbox/200", { width: 390, height: 520 }, async (page, api) => {
  await until(page, rows);
  const [one] = await first(page, 1);
  const [x, y] = await lift(page, message(one));
  await page.fingers([[x, y + 20]]);
  await until(page, `${drawer} && ${account("Work")}`);
  const list = `${drawer}.querySelector("nav")`;
  const box = await ask(page, `(({ bottom }) => bottom)(${list}.getBoundingClientRect())`);
  await page.fingers([[60, box - 30]]);
  await until(page, `${account("Work")}.getBoundingClientRect().bottom < ${box - 60}`);
  await page.fingers([[60, 250]]);
  await atRest(page, list);
  await over(page, account("Work"));
  await until(page, `${account("Work")}.querySelector("[aria-expanded]").ariaExpanded === "true"`);
  await page.fingers([[60, 250]]);
  await ask(page, `${folder("Papierkorb", "Work")}.scrollIntoView({ block: "center" })`);
  await over(page, folder("Papierkorb", "Work"));
  await until(page, `${lit} === "Papierkorb"`);
  await page.fingers([]);
  await until(page, `!${drawer} && ${gone(one)}`);
  await last(api, [{ ids: [one], action: "trash" }]);
});

inBrowser("a message that is held and let go is selected, and takes the others along", "/mailbox/100", phone, async (page, api) => {
  await until(page, rows);
  const [one, two, three] = await first(page, 3);
  await lift(page, message(one));
  await page.fingers([]);
  await until(page, `${chosen} === "${one}" && !${lifted}`);
  await lift(page, message(three));
  await page.fingers([]);
  await until(page, `${chosen} === "${one},${three}"`);
  assert.deepEqual([await ask(page, "location.pathname"), actions(api)], ["/mailbox/100", []]);
  const [x, y] = await lift(page, message(three));
  assert.equal(await ask(page, `${lifted}.innerText`), "2 Nachrichten");
  await page.fingers([[x, y + 20]]);
  await until(page, drawer);
  await over(page, folder("Papierkorb", "Personal"));
  await page.fingers([]);
  await until(page, `${gone(one, three)} && ${message(two)}`);
  await last(api, [{ ids: [one, three], action: "trash" }]);
});

inBrowser("with a finger next to the folders, on a large tablet", "/mailbox/100", { ...wide, height: 1000, finger: true }, async (page, api) => {
  await until(page, rows);
  const [one] = await first(page, 1);
  await lift(page, message(one));
  await over(page, folder("Archiv"));
  await until(page, `${lit} === "Archiv" && !${drawer}`);
  await page.fingers([]);
  await until(page, gone(one));
  await last(api, [{ ids: [one], action: "archive" }]);
});

inBrowser("a finger that moves at once scrolls, and a second one gives up", "/mailbox/100", phone, async (page, api) => {
  await until(page, rows);
  const [one, , three] = await first(page, 3);
  const [x, y] = await lift(page, message(one));
  await page.fingers([[x, y + 20]]);
  await until(page, drawer);
  await page.fingers([[x, y + 20], [x, y + 200]]);
  await until(page, `!${lifted} && !${drawer}`);
  await page.fingers([]);
  const from = await middle(page, message(three));
  await page.swipe(from, [from[0], from[1] - 150]);
  await until(page, "document.querySelector('[data-list] ul').parentElement.scrollTop > 0");
  assert.equal(await ask(page, `!!${lifted}`), false);
  assert.deepEqual(actions(api), []);
});

inBrowser("on a phone, a contact onto another address book, and one that is only held opens", "/contacts", phone, async (page, api) => {
  await until(page, contact(1));
  const [x, y] = await lift(page, contact(1));
  await page.fingers([[x, y + 20]]);
  await until(page, `${drawer} && ${cell("Konten", "Club")}`);
  await over(page, cell("Konten", "Club"));
  await until(page, `${lit} === "Club"`);
  await page.fingers([]);
  await until(page, `!${drawer} && ${notice}?.includes("ist jetzt in „Club“")`);
  assert.deepEqual(sent(api, "PUT /contacts/1"), [{ etag: "1", addressBookId: 2 }]);
  await lift(page, contact(2));
  await page.fingers([]);
  await until(page, at("/contacts/2"));
}, { readOnlyBooks: [] });

// --- contacts -------------------------------------------------------------------

const groups = [{ name: "Chor", members: [2] }, { name: "Nachbarn", id: 0, members: [4] }];

inBrowser("a contact onto another address book, and back", "/contacts/1", { ...wide, height: 1000 }, async (page, api) => {
  await until(page, `${contact(1)} && heading() !== ""`);
  await pickUp(page, contact(1));
  await carry(page, cell("Konten", "Contacts"));
  await until(page, `${lit} === ""`); // it is there
  await carry(page, cell("Konten", "Club"));
  await until(page, `${lit} === "Club"`);
  await letGo(page, cell("Konten", "Club"));
  // There it is another one, which stays open.
  await until(page, `${notice}?.includes("ist jetzt in „Club“") && ${at("/contacts/501")} && ${contact(501)} && !${contact(1)}`);
  assert.deepEqual(sent(api, "PUT /contacts/1"), [{ etag: "1", addressBookId: 2 }]);
  await undo(page);
  await until(page, `${notice}?.includes("ist jetzt in „Contacts“") && ${at("/contacts/1001")}`);
  assert.deepEqual(sent(api, "PUT /contacts/501"), [{ etag: "2", addressBookId: 1 }]);
}, { groups, readOnlyBooks: [] });

inBrowser("the chosen address book loses the contact at once", "/contacts", { ...wide, height: 1000 }, async (page) => {
  await until(page, contact(1));
  await ask(page, `${cell("Konten", "Contacts")}.querySelector("button").click()`);
  await until(page, "heading() === 'Contacts'");
  await pickUp(page, contact(1));
  await carry(page, cell("Konten", "Club"));
  await letGo(page, cell("Konten", "Club"));
  await until(page, `!${contact(1)} && ${notice}?.includes("ist jetzt in")`);
}, { readOnlyBooks: [] });

inBrowser("a contact onto groups, and out again", "/contacts", { ...wide, height: 1000 }, async (page, api) => {
  await until(page, `${contact(1)} && ${cell("Gruppen", "Chor")}`);
  const id = api.groups.find((g) => g.name === "Chor").id;
  await pickUp(page, contact(2));
  await carry(page, cell("Gruppen", "Chor"));
  await until(page, `${lit} === ""`); // is in it
  await page.cancelDrag();
  await pickUp(page, contact(1));
  await carry(page, cell("Gruppen", "Chor"));
  await until(page, `${lit} === "Chor"`);
  await letGo(page, cell("Gruppen", "Chor"));
  await until(page, `${notice}?.includes("ist jetzt in „Chor“")`);
  assert.deepEqual(api.groups.find((g) => g.name === "Chor").members, [2, 1]);
  await undo(page);
  await until(page, `${notice}?.includes("ist nicht mehr in „Chor“")`);
  assert.deepEqual(sent(api, `PUT /contact-groups/${id}`), [{ add: [1] }, { remove: [1] }]);
  await pickUp(page, contact(1));
  await carry(page, cell("Gruppen", "Nachbarn"));
  await letGo(page, cell("Gruppen", "Nachbarn"));
  await until(page, `${notice}?.includes("ist jetzt in „Nachbarn“")`);
}, { groups });

inBrowser("address books of others, of another account and to read take nothing", "/contacts", { ...wide, height: 1100 }, async (page) => {
  await until(page, contact(1));
  await pickUp(page, contact(1));
  for (const name of ["Club", "Singers"]) {
    await carry(page, `document.querySelector('nav span[title="${name}"]').closest(".group\\\\/row")`);
    await until(page, `${lit} === ""`);
  }
  await page.cancelDrag();
}, { allInOne: true, sharedCalendars: true });

// --- without a mouse ------------------------------------------------------------

inBrowser("v moves without a mouse", "/", wide, async (page, api) => {
  await until(page, rows);
  const all = await ask(page, "fetch('/api/v1/views/inbox?limit=20').then((r) => r.json()).then((p) => p.messages.map((m) => [m.accountId, m.id]))");
  const [one, two] = [1, 2].map((n) => all.find(([a]) => a === n)[1]);
  await check(page, one);
  await check(page, two);
  await ask(page, "document.activeElement.blur()");
  await page.press("v");
  await until(page, `${notice}?.startsWith("Diese Nachrichten sind in mehreren Konten.")`);
  await check(page, two);
  await ask(page, "document.activeElement.blur()");
  await page.press("v");
  await until(page, "document.querySelector('dialog[open] input') === document.activeElement");
  await page.press("Escape");
  await until(page, "!document.querySelector('dialog[open]')");
  await page.press("v");
  await until(page, "document.querySelector('dialog[open] input') === document.activeElement");
  await page.type("2026");
  await page.press("Enter");
  await until(page, `${gone(one)} && !document.querySelector("dialog[open]")`);
  await happens(() => actions(api).at(-1)?.action === "move");
  await page.press("?");
  await until(page, "[...document.querySelectorAll('dialog[open] kbd')].some((k) => k.innerText === 'v' && k.closest('div').innerText.includes('In einen anderen Ordner verschieben'))");
});
});
