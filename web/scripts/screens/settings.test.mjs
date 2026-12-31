// The settings in a real browser, with a made-up API. See browser.mjs.

import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe } from "node:test";
import { ask, click, drawer, happens, inBrowser, phone, quiet, tooSmall, until, wide } from "../browser.mjs";
import { notice } from "../writing.mjs";
import { areas, at, dialog, discard, entry, field, nav, open, pick, sent, stay, type } from "../settings.mjs";

describe("the settings", { concurrency: 4 }, () => {
for (const width of [390, 768, 1024, 1280, 1440]) {
  const onPhone = width === 390;
  const see = `({
    rail: !!rail(), areas: ${nav} ? Math.round(${nav}.getBoundingClientRect().width) : 0, bottom: all("nav").some((n) => n.getAttribute("aria-label") === "Seiten"),
    menu: all("[data-menu]").length, back: !!button("Zurück zu"), mains: all("main").length, headings: all("h1").length,
  })`;
  inBrowser(`what shows where at ${width} px`, "/settings", { width, height: 844 }, async (page) => {
    // Alone, the address has the list on a phone, and the first area next to it on a computer.
    await until(page, onPhone ? "heading() === 'Einstellungen'" : `${open("accounts")} && button('Personal bearbeiten')`);
    const computer = { rail: true, areas: 272, bottom: false, menu: 0, back: false, mains: 1, headings: 1 };
    assert.deepEqual(await ask(page, see), onPhone ? { rail: false, areas: 390, bottom: true, menu: 1, back: false, mains: 1, headings: 1 } : computer);
    assert.equal(await ask(page, `current(${nav})`), onPhone ? "" : "Konten");
    assert.deepEqual(await ask(page, `[...${nav}.querySelectorAll("button:not([aria-label])")].map((b) => b.innerText.split("\\n")[0])`), Object.values(areas));
    assert.equal(await ask(page, "!!button('Abmelden')"), onPhone); // computers have it in the menu

    await click(page, "Darstellung");
    await until(page, `${open("appearance")} && ${at("/settings/appearance")} && ${field("Dunkel")}`);
    assert.deepEqual(await ask(page, see), onPhone ? { rail: false, areas: 0, bottom: false, menu: 0, back: true, mains: 1, headings: 1 } : computer);
    const [content, page_] = await ask(page, "[document.querySelector('main h2').closest('section').getBoundingClientRect().width, document.documentElement.scrollWidth - innerWidth]");
    assert.ok(content <= 720 && content > 300, String(content));
    assert.equal(page_, 0);
  });
}

for (const width of [320, 390, 768, 1024, 1200, 1440]) {
  inBrowser(`nothing scrolls sideways at ${width} px`, "/settings", { width, height: 700 }, async (page) => {
    for (const path of ["", ...Object.keys(areas).map((id) => `/${id}`), "/accounts/1", "/accounts/new", "/accounts/1/senders", "/accounts/1/rules", "/users/2", "/users/new"]) {
      await ask(page, `(history.replaceState(null, "", "/settings${path}"), dispatchEvent(new Event("popstate")))`);
      await until(page, `${path ? "heading() !== 'Einstellungen' && " : ""}document.querySelector("main :is(button, label, section p)")`);
      const out = await ask(page, `[document.documentElement.scrollWidth - innerWidth, ...all("main, main div, main ul, nav").filter((el) => el.scrollWidth > el.clientWidth + 1 && getComputedStyle(el).overflowX !== "hidden").map((el) => el.outerHTML.slice(0, 160))]`);
      assert.deepEqual(out, [0], path);
    }
  }, { long: true, stopped: [2], nameless: [3], notified: true, imageSenders: [`anna@${"b".repeat(60)}.example`] });
}

for (const [id, title] of Object.entries(areas)) {
  inBrowser(`the area ${id} has an address, also after a reload`, `/settings/${id}`, wide, async (page) => {
    const there = `heading() === ${JSON.stringify(title)} && current(${nav}) === ${JSON.stringify(title)}`;
    await until(page, there);
    await page.reload();
    await until(page, there);
    assert.equal(await ask(page, "location.pathname"), `/settings/${id}`);
  });
}

/** What each list of values says, by the group it is in: that of an account, or none. */
const chosen = `[...document.querySelectorAll("main select")].map((s) => [s.closest("fieldset")?.querySelector("legend > span:last-child").innerText ?? "", s.closest("label").innerText.split("\\n")[0], s.selectedOptions[0].text].join(": "))`;
const choices = (name) => `[...${field(name)}.options].map((o) => o.text)`;
const choose = (page, account, name, value) =>
  ask(page, `(() => {
    const f = [...document.querySelectorAll("fieldset")].find((f) => f.querySelector("legend").innerText.endsWith(${JSON.stringify(account)}));
    const s = [...f.querySelectorAll("label")].find((l) => l.innerText.startsWith(${JSON.stringify(name)})).querySelector("select");
    Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, "value").set.call(s, ${JSON.stringify(value)}); s.dispatchEvent(new Event("change", { bubbles: true }));
  })()`);

inBrowser("how often Scrinium looks", "/settings/advanced", wide, async (page, api) => {
  await until(page, `${chosen}.length === 7`);
  assert.deepEqual(await ask(page, chosen), [
    ": Andere Mailordner: Alle 5 Minuten", ": Kalender, Kontakte und Aufgaben: Alle 2 Minuten", ": Kalender von einer Adresse: Wie der Kalender selbst es will",
    // Each account has only what there is of it.
    "Personal: Andere Mailordner: Wie bei allen Konten", "Work: Andere Mailordner: Wie bei allen Konten", "Club: Andere Mailordner: Wie bei allen Konten", "Scrinium: Kalender, Kontakte und Aufgaben: Wie bei allen Konten",
  ]);
  assert.deepEqual(await ask(page, choices("Andere Mailordner")), ["Jede Minute", "Alle 2 Minuten", "Alle 5 Minuten", "Alle 15 Minuten", "Alle 30 Minuten", "Jede Stunde"]);
  assert.deepEqual(await ask(page, choices("Kalender von einer Adresse")), ["Wie der Kalender selbst es will", "Jede Stunde", "Alle sechs Stunden", "Einmal am Tag"]);
  assert.ok(!(await ask(page, "document.querySelector('main').innerText.includes('Auf diesem Server')")));

  await pick(page, "Andere Mailordner", "15");
  await pick(page, "Kalender, Kontakte und Aufgaben", "60");
  await pick(page, "Kalender von einer Adresse", "1440");
  await choose(page, "Work", "Andere", "60");
  await choose(page, "Scrinium", "Kalender", "1");
  await happens(() => sent(api, "PATCH /preferences").length === 3 && api.asked.filter((a) => a.includes("/pace")).length === 2);
  assert.deepEqual(sent(api, "PATCH /preferences"), [{ syncFoldersMinutes: 15 }, { syncDavMinutes: 60 }, { syncFeedsMinutes: 1440 }]);
  assert.deepEqual([...sent(api, "PUT /accounts/2/pace"), ...sent(api, "PUT /accounts/90/pace")], [{ syncFoldersMinutes: 60, syncDavMinutes: 0 }, { syncFoldersMinutes: 0, syncDavMinutes: 1 }]);
  await page.reload();
  await until(page, `${chosen}.length === 7`);
  assert.deepEqual((await ask(page, chosen)).map((c) => c.split(": ").at(-1)), ["Alle 15 Minuten", "Jede Stunde", "Einmal am Tag", "Wie bei allen Konten", "Jede Stunde", "Wie bei allen Konten", "Jede Minute"]);
});

inBrowser("no more often than the administrator allows", "/settings/advanced", wide, async (page, api) => {
  await until(page, `${chosen}.length === 7`);
  assert.deepEqual(await ask(page, choices("Andere Mailordner")), ["Alle 15 Minuten", "Alle 30 Minuten", "Jede Stunde"]);
  // What was chosen before shows as what counts now.
  assert.deepEqual((await ask(page, chosen)).slice(0, 2).map((c) => c.split(": ").at(-1)), ["Alle 15 Minuten", "Jede Stunde"]);
  assert.ok(await ask(page, "document.querySelector('main').innerText.includes('Auf diesem Server höchstens alle 15 Minuten.')"));
  assert.deepEqual(sent(api, "PATCH /preferences"), []);
}, { minSyncMinutes: 15, pace: { syncFoldersMinutes: 1, syncDavMinutes: 60 } });

inBrowser("a choice that cannot be stored goes back", "/settings/advanced", wide, async (page) => {
  await until(page, `${chosen}.length === 7`);
  await choose(page, "Work", "Andere", "60");
  await until(page, `document.querySelector("main [role=alert]") && ${chosen}[4].endsWith("Wie bei allen Konten")`);
  await pick(page, "Andere Mailordner", "60");
  await until(page, `document.querySelectorAll("main [role=alert]").length === 2 && ${chosen}[0].endsWith("Alle 5 Minuten")`);
}, { failing: ["PATCH /preferences", "PUT /accounts/2/pace"] });

inBrowser("an account and its addresses have addresses", "/settings/accounts", wide, async (page) => {
  const list = `${open("accounts")} && ${at("/settings/accounts")}`;
  await click(page, "Personal bearbeiten");
  const form = `${at("/settings/accounts/1")} && heading() === "Personal bearbeiten" && ${field("Name des Kontos")}?.value === "Personal" && current(${nav}) === "Konten"`;
  await until(page, form);
  await page.reload();
  await until(page, form);
  await click(page, "Zurück zu den Konten");
  await until(page, `${list} && document.activeElement === ${entry("/settings/accounts/1")}`);
  await ask(page, `${entry("/settings/accounts/2/senders")}.click()`);
  const senders = `${at("/settings/accounts/2/senders")} && heading() === "Adressen und Signaturen von Work" && document.querySelector("main").innerText.includes("robin@company.example")`;
  await until(page, senders);
  await page.reload();
  await until(page, senders);
  await page.run("history.back()");
  await until(page, list);
  await click(page, "Konto hinzufügen");
  await until(page, `${at("/settings/accounts/new")} && heading() === "Konto hinzufügen"`);
  await click(page, "Abbrechen"); // nothing was entered, so nothing asks
  await until(page, `${list} && document.activeElement === ${entry("/settings/accounts/new")}`);
});

for (const path of ["/settings/accounts/99", "/settings/accounts/99/senders", "/settings/accounts/nothing"]) {
  inBrowser(`${path} says that there is none`, path, wide, async (page) => {
    await until(page, "document.querySelector('main').innerText.includes('Dieses Konto gibt es nicht')");
    await click(page, "Zurück zu den Konten");
    await until(page, `${at("/settings/accounts")} && button("Personal bearbeiten")`);
    // It has not left an entry behind.
    assert.equal(await page.run("history.length"), 2);
  });
}

inBrowser("an address that no area has is the start of the settings", "/settings/nothing", wide, (page) => until(page, open("accounts")));

inBrowser("the addresses of an account that is only read say so", "/settings/accounts/1/senders", wide, async (page) => {
  await until(page, "document.querySelector('main').innerText.includes('Dieses Konto ist nur zum Lesen da.')");
  assert.equal(await ask(page, "!!button('Adresse hinzufügen')"), false);
  await click(page, "Zurück zu den Konten");
  await until(page, entry("/settings/accounts/2/senders"));
  assert.equal(await ask(page, `!!${entry("/settings/accounts/1/senders")}`), false);
}, { readOnly: [1] });

// The first address is for sign-ins that were started before an update.
for (const path of ["/settings?signin", "/settings/accounts?signin"]) {
  for (const [how, size] of [["well", phone], ["badly", wide]]) {
    inBrowser(`${path} shows a sign-in that went ${how}`, path, size, async (page) => {
      const said = how === "well" ? "✓ Du bist angemeldet." : "Die Anmeldung hat nicht geklappt.";
      await until(page, `${open("accounts")} && location.href.endsWith("/settings/accounts") && document.querySelector("main").innerText.includes(${JSON.stringify(said)})`);
      assert.equal(await ask(page, "document.querySelector('main [role=alert], main [role=status]').getAttribute('role')"), how === "well" ? "status" : "alert");
      await page.reload(); // it is told once
      await until(page, `${open("accounts")} && button("Personal bearbeiten")`);
      assert.equal(await ask(page, `document.querySelector("main").innerText.includes(${JSON.stringify(said)})`), false);
    }, { signedIn: how });
  }
}

/** Every setting by its name, with its area, and which preference it is. */
const settings = [
  ["Konto hinzufügen", "accounts"],
  ["Personal bearbeiten", "accounts"],
  ["Pausieren", "accounts"],
  ["Konto löschen", "accounts"],
  ["Adressen und Signaturen", "accounts"],
  ["Regeln und Abwesenheit", "accounts"],
  ["Nachrichten beim Öffnen als gelesen markieren", "mail", "markSeenOnOpen"],
  ["Nachrichten zu Unterhaltungen zusammenfassen", "mail", "conversations"],
  ["Neue Nachrichten mit Formatierung beginnen", "mail", "formatting"],
  ["Zurückholen nach dem Senden", "mail", "undoSeconds"],
  ["Namen suchen …", "mail"],
  ["travel@example.org entfernen", "mail"],
  ["Family als Datei speichern", "calendar"],
  ["Dateien auswählen …", "calendar"],
  ["Alles als Datei speichern", "calendar"],
  ["Aufgaben im Kalender an dem Tag zeigen, an dem sie fällig sind", "calendar", "tasksInCalendar"],
  ["Hoher Kontrast", "appearance", "theme"],
  ["Dunkel", "appearance", "colorMode"],
  ["Sprache von Scrinium", "appearance", "language"],
  ["Für dieses Gerät einschalten", "notifications"],
  ["Work", "notifications"],
  ["Benachrichtigungen zeigen", "notifications", "notifyDetail"],
  ["An Termine erinnern", "notifications", "reminders"],
  ["Zahl der ungelesenen Nachrichten am Symbol der App zeigen", "notifications", "unreadBadge"],
  ["Anzeigen", "shared"],
  ["Passwort ändern", "security"],
  ["Einschalten", "security"],
  ["Schlüssel erzeugen", "encryption"],
  ["Passkey hinzufügen", "security"],
  ["Chrome, Linux umbenennen", "security"],
  ["Chrome, Linux löschen", "security"],
  ["Überall sonst abmelden", "security"],
  ["Benutzer hinzufügen", "users"],
  ["Andere Mailordner", "advanced", "syncFoldersMinutes"],
  ["Kalender, Kontakte und Aufgaben", "advanced", "syncDavMinutes"],
  ["Kalender von einer Adresse", "advanced", "syncFeedsMinutes"],
];
/** What the browser has for each control in the area: its label, or its own text. */
const controls = `[...document.querySelectorAll("main button, main a[href], main label")].filter(visible).map((el) =>
  (el.ariaLabel ?? (el.matches("label") ? [...el.querySelectorAll(":scope > span:not([aria-hidden]):not(:has([aria-hidden]))")][0] ?? el : el).innerText).trim())`;

inBrowser("every setting is in exactly one area, and changes what it is for", "/settings/accounts", { ...wide, before: "Object.defineProperty(Notification, 'permission', { get: () => 'default' });" }, async (page, api) => {
  const found = {};
  for (const id of Object.keys(areas)) {
    await click(page, areas[id]);
    const expected = settings.filter(([, area]) => area === id).map(([name]) => name);
    await until(page, `${open(id)} && ${JSON.stringify(expected)}.every((name) => ${controls}.includes(name))`);
    for (const name of new Set(await ask(page, controls))) {
      (found[name] ??= []).push(id);
    }
  }
  assert.deepEqual(settings.map(([name]) => [name, found[name]]), settings.map(([name, area]) => [name, [area]]));
  await until(page, "document.querySelector('main').innerText.includes('Version 0.11.0')"); // the last area is open

  // All preferences that the API knows, but for the order of the contacts, which is on their page.
  const preferences = settings.filter(([, , key]) => key);
  assert.deepEqual(preferences.map(([, , key]) => key).sort(), api.preferences.filter((key) => key !== "contactOrder").sort());
  const values = { undoSeconds: "20", notifyDetail: "none", language: "en", syncFoldersMinutes: "1", syncDavMinutes: "30", syncFeedsMinutes: "360" };
  for (const [name, area, key] of preferences.toSorted(([, , a]) => (a === "language" ? 1 : -1))) {
    await click(page, areas[area]);
    await until(page, `${open(area)} && document.querySelector("main label")`);
    if (key in values) {
      await until(page, field(name));
      await pick(page, name, values[key]);
    } else {
      await ask(page, `[...document.querySelectorAll("main label")].find((l) => l.innerText.includes(${JSON.stringify(name)})).querySelector("input").click()`);
    }
    for (const end = Date.now() + 30_000; !sent(api, "PATCH /preferences").some((change) => Object.keys(change).join() === key); ) {
      assert.ok(Date.now() < end, key);
      await new Promise((resolve) => setTimeout(resolve, 20));
    }
  }
  assert.deepEqual(Object.assign({}, ...sent(api, "PATCH /preferences")), {
    markSeenOnOpen: false, conversations: false, formatting: true, undoSeconds: 20, theme: "contrast", colorMode: "dark", notifyDetail: "none", reminders: false, unreadBadge: false, tasksInCalendar: false, language: "en",
    syncFoldersMinutes: 1, syncDavMinutes: 30, syncFeedsMinutes: 360,
  });
  await until(page, "heading() === 'Appearance'");
}, { notified: true, imageSenders: ["travel@example.org"], tasks: true });

inBrowser("a setting that could not be stored goes back, and says so", "/settings/mail", wide, async (page) => {
  const box = field("Nachrichten beim Öffnen als gelesen markieren");
  await until(page, box);
  await ask(page, `${box}.click()`);
  await until(page, "document.querySelector('main [role=alert]')?.innerText.startsWith('Nicht gespeichert')");
  await until(page, `${box}.checked`);
}, { failing: ["PATCH /preferences"] });

const name = "Name des Kontos";
inBrowser("a form with changes asks before it is left: a link, back, a reload", "/settings/mail", wide, async (page, api) => {
  await click(page, "Konten");
  await click(page, "Personal bearbeiten");
  await until(page, field(name));
  const kept = `!${dialog} && ${at("/settings/accounts/1")} && ${field(name)}?.value === "Zuhause"`;
  const asks = `${dialog}?.innerText.includes("Das Konto ist noch nicht gespeichert.") && ${at("/settings/accounts/1")}`;
  await type(page, name, "Zuhause");

  for (const leave of ["button('Darstellung').click()", "history.back()", "history.go(-2)", "button('Zurück zu den Konten').click()", "button('Abbrechen').click()", "button('Kontakte').click()"]) {
    await ask(page, leave);
    await until(page, asks);
    await stay(page);
    await until(page, kept);
  }
  // Back once more while it asks changes nothing.
  await page.run("history.back()");
  await until(page, asks);
  await page.run("history.back()");
  await until(page, asks);
  assert.equal(await ask(page, "document.querySelectorAll('dialog[open]').length"), 1);
  await stay(page);
  await until(page, kept);
  assert.equal(await ask(page, "!!button('Rückgängig')"), false);

  await page.reloadAndStay();
  await until(page, kept);
  assert.deepEqual(page.questions(), ["beforeunload"]);

  // Giving up leads to where the user wanted to go.
  await page.run("history.go(-2)");
  await until(page, asks);
  await discard(page);
  await until(page, `${at("/settings/mail")} && ${open("mail")}`);
  await page.run("history.forward()");
  await until(page, `${at("/settings/accounts")} && ${open("accounts")}`);
  await page.reload();
  assert.deepEqual(page.questions(), ["beforeunload"]);
  assert.equal(api.accounts[0].name, "Personal");
});

inBrowser("a form without changes, or that was saved, asks nothing", "/settings/accounts", wide, async (page, api) => {
  await click(page, "Personal bearbeiten");
  await until(page, field(name));
  await page.reload();
  await until(page, field(name));
  await page.run("history.back()");
  await until(page, at("/settings/accounts"));
  await click(page, "Personal bearbeiten");
  await type(page, name, "Zuhause");
  await type(page, name, "Personal"); // as before
  await click(page, "Darstellung");
  await until(page, open("appearance"));
  await page.run("history.back()");
  await until(page, field(name));

  await type(page, name, "Zuhause");
  await page.press("Enter");
  await until(page, `${at("/settings/accounts")} && button("Zuhause bearbeiten") && !${dialog}`);
  assert.deepEqual(page.questions(), []);
  // Pausing is not part of the form.
  const [change] = sent(api, "PATCH /accounts/1");
  assert.equal(change.name, "Zuhause");
  assert.ok(!("enabled" in change) && !("password" in change));
});

inBrowser("on a phone, the arrow of a form asks, too", "/settings/accounts/1/senders", phone, async (page, api) => {
  await click(page, "robin@example.org bearbeiten");
  await type(page, "Name, den andere sehen", "Robin");
  await click(page, "Zurück zu den Konten");
  await until(page, `${dialog}?.innerText.includes("Die Adresse ist noch nicht gespeichert.")`);
  await stay(page);
  // Another form would take its place.
  await click(page, "Adresse hinzufügen");
  await until(page, dialog);
  await discard(page);
  await type(page, "E-Mail-Adresse", "post@example.org");
  await ask(page, "document.querySelector('main form').requestSubmit()");
  await until(page, "button('post@example.org bearbeiten')");
  assert.deepEqual(sent(api, "POST /accounts/1/senders"), [{ address: "post@example.org", name: "Robin Taylor", signature: "" }]);
  await click(page, "Zurück zu den Konten");
  await until(page, `${open("accounts")} && !${dialog}`);
});

inBrowser("on phones, the list leads to the areas, and back to its entries", "/", phone, async (page) => {
  await until(page, "all('[data-menu]').length === 1");
  await ask(page, "all('[data-menu]')[0].click()");
  await until(page, drawer);
  await ask(page, `[...${drawer}.querySelectorAll("button")].find((b) => b.innerText.trim() === "Einstellungen").click()`);
  const list = `heading() === "Einstellungen" && ${at("/settings")} && !${dialog}`;
  await until(page, list);
  const length = await page.run("history.length");
  for (const leave of ["button('Zurück zu den Einstellungen').click()", "history.back()"]) {
    await ask(page, `${entry("/settings/security")}.click()`);
    await until(page, `${open("security")} && document.activeElement === document.querySelector("h1")`);
    await ask(page, leave);
    await until(page, `${list} && document.activeElement === ${entry("/settings/security")}`);
    assert.equal(await page.run("history.length"), length + 1);
  }
  // The drawer still has the folders there, and leads back to the mail.
  await ask(page, "all('[data-menu]')[0].click()");
  await until(page, `${drawer}?.innerText.includes("Posteingänge")`);
  assert.equal(await ask(page, `${drawer}.innerText.includes("Konten")`), false);
});

inBrowser("on phones, an area that was opened from elsewhere leads to the list, too", "/contacts", phone, async (page) => {
  await click(page, "Einstellungen öffnen");
  await until(page, open("accounts"));
  await click(page, "Zurück zu den Einstellungen");
  await until(page, "heading() === 'Einstellungen'");
  await page.run("history.back()"); // the area is not in between
  await until(page, at("/contacts"));
}, { login: false });

for (const [size, dark] of [[phone, false], [{ width: 768 }, true], [{ width: 1024 }, false], [wide, true]]) {
  inBrowser(`about Scrinium at ${size.width} px${dark ? ", dark" : ""}`, "/settings/about", { ...size, dark }, async (page, api) => {
    await until(page, `${open("about")} && document.querySelector("main").innerText.includes("Version 0.11.0 · Datenbank-Version 29")`);
    assert.ok(api.asked.includes("GET /status"));
    const { own, parts } = JSON.parse(readFileSync(new URL("../../src/licenses.json", import.meta.url), "utf8"));
    const shows = await ask(page, `(() => {
      const main = document.querySelector("main");
      return {
        parts: main.querySelectorAll("li").length, react: main.innerText.includes("19."), hidden: !visible(main.querySelector("details p")),
        links: [...main.querySelectorAll("a")].map((a) => [a.getAttribute("href"), a.target, a.rel].join(" ")),
        logo: [...main.querySelectorAll("img")].map((i) => i.getAttribute("src") + " " + Math.round(i.getBoundingClientRect().width)), sideways: document.documentElement.scrollWidth > innerWidth,
      };
    })()`);
    assert.deepEqual(shows, {
      parts: parts.length, react: true, hidden: true, links: ["https://github.com/juggle55/scrinium _blank noreferrer", "/licenses.txt _blank noreferrer"],
      logo: ["/icon.svg 96"], sideways: false,
    });
    await ask(page, "document.querySelector('main summary').click()");
    await until(page, "visible(document.querySelector('main details p'))");
    const words = (text) => text.replace(/\s+/g, " ").trim();
    assert.equal(words(await ask(page, "document.querySelector('main details p').innerText")), words(own));
    assert.match(await page.run("fetch('/licenses.txt').then((r) => r.text())"), /SIL OPEN FONT LICENSE/i);
    assert.deepEqual(await ask(page, tooSmall(44)), []);
  });
}

inBrowser("logging out on a phone", "/settings", phone, async (page, api) => {
  await click(page, "Abmelden");
  await until(page, "button('Anmelden') && document.querySelector('input[type=password]')");
  assert.ok(api.asked.includes("POST /auth/logout"));
});

inBrowser("after choosing an area, the focus is on its heading", "/settings", wide, async (page) => {
  await until(page, open("accounts"));
  assert.equal(await ask(page, "document.activeElement === document.body"), true); // nobody has chosen it
  await ask(page, `[...${nav}.querySelectorAll("button")].at(-6).focus()`);
  await page.press("Enter");
  await until(page, `${open("security")} && document.activeElement === document.querySelector("h1")`);
  await page.press("Tab");
  assert.ok(await ask(page, "document.querySelector('main').contains(document.activeElement)"));
});

const links = {
  "a stopped account in the folders": ["/", "/settings/accounts/2", "[...folders().querySelectorAll('button')].find((b) => b.innerText.includes('Der Server hat')).click()", { stopped: [2] }],
  "a stopped account among its own folders": ["/mailbox/200", "/settings/accounts/2", "[...folders().querySelectorAll('button')].find((b) => b.innerText.includes('Der Server hat')).click()", { stopped: [2] }],
  "no account yet": ["/", "/settings/accounts", "button('Einstellungen öffnen').click()", { accounts: 0 }],
  "images of trusted senders": ["/m/1002", "/settings/mail", "button('Bilder mancher Absender').click()", { remoteImages: true }],
  "no login to the calendar server": ["/calendar", "/settings/accounts", "button('Einstellungen öffnen').click()", { login: false }],
  "a calendar login that has stopped": ["/calendar", "/settings/accounts/90", "button('Einstellungen öffnen').click()", { calendarStopped: true }],
  "no login for the contacts": ["/contacts", "/settings/accounts", "button('Einstellungen öffnen').click()", { login: false }],
  "an account without a name": ["/settings/accounts", "/settings/accounts/3/senders", "button('Namen eingeben').click()", { nameless: [3] }],
  "the rail": ["/", "/settings", "button('Einstellungen').click()", {}],
};
for (const [what, [from, to, follow, options]] of Object.entries(links)) {
  inBrowser(`${what} leads to ${to}`, from, wide, async (page) => {
    await until(page, `(() => { try { return ${follow.replace(/\.click\(\)$/, "")}; } catch { return false; } })()`);
    await ask(page, follow);
    await until(page, `${at(to)} && heading() && document.querySelector("main button")`);
  }, options);
}

inBrowser("what needs attention has a dot at its area", "/settings/app", wide, async (page) => {
  const marked = `[...${nav}.querySelectorAll("button")].filter((b) => b.querySelector("[role=img][aria-label='braucht deine Aufmerksamkeit']")).map((b) => b.innerText.trim()).join()`;
  await until(page, `${marked} === "Konten,Sicherheit"`);
}, { stopped: [2], calendarStopped: true, copiedPasskey: true });
for (const [what, options] of Object.entries({ "a missing password": { withoutPassword: [2] }, "a missing name": { nameless: [3] } })) {
  inBrowser(`${what} has a dot, also in the list on phones`, "/settings", phone, async (page) => {
    await until(page, `${entry("/settings/accounts")}.querySelector("[role=img][aria-label='braucht deine Aufmerksamkeit']")`);
    assert.equal(await ask(page, `${nav}.querySelectorAll("[role=img]").length`), 1);
  }, options);
}
inBrowser("without trouble, there is no dot", "/settings/accounts", wide, async (page) => {
  await until(page, "document.querySelector('main').innerText.match(/Aktuell/g)?.length === 4 && rail()");
  await until(page, "button('Personal bearbeiten')");
  assert.equal(await ask(page, `${nav}.querySelectorAll("[role=img]").length`), 0);
});

inBrowser("accounts: pausing, deleting, and a name that stays empty", "/settings/accounts", wide, async (page, api) => {
  const box = (text) => `[...document.querySelectorAll("main li")].find((li) => li.innerText.includes(${JSON.stringify(text)}))`;
  const press = (account, label) => ask(page, `[...${box(account)}.querySelectorAll("button")].find((b) => (b.ariaLabel ?? b.innerText) === ${JSON.stringify(label)}).click()`);
  await until(page, `${box("Personal")}?.innerText.includes("Aktuell")`);
  await press("Personal", "Pausieren");
  await until(page, `${box("Personal")}.innerText.includes("Fortsetzen")`);
  assert.equal(api.accounts[0].enabled, false);
  await press("Club", "Ohne Namen senden");
  await until(page, `!${box("Club")}.innerText.includes("ohne Namen")`);
  assert.deepEqual(sent(api, "PATCH /accounts/3/senders/30"), [{ name: "" }]);
  await press("Work", "Konto löschen");
  await until(page, `${box("Work")}.querySelector("[role=alert]")`);
  await ask(page, `${box("Work")}.querySelector("[role=alert] button").click()`);
  await until(page, `!${box("Work")}`);
  assert.deepEqual(api.accounts.map((a) => a.id), [1, 3, 90]);
}, { nameless: [3] });

inBrowser("a new account: testing, what is missing, and saving", "/settings/accounts", wide, async (page, api) => {
  await click(page, "Konto hinzufügen");
  await until(page, `document.activeElement === ${field("E-Mail-Adresse")}`);
  await click(page, "Verbindung testen"); // the browser says what is missing
  assert.equal(await ask(page, "document.querySelector('main form').matches(':invalid')"), true);
  await type(page, "E-Mail-Adresse", "neu@example.org");
  await type(page, "Passwort", "geheim");
  await ask(page, "document.querySelectorAll('main fieldset label')[1] && true");
  for (const [i, host] of ["imap.example.org", "smtp.example.org"].entries()) {
    await ask(page, `(() => { const f = [...document.querySelectorAll("main fieldset input:not([type])")][${i}]; f.focus(); f.select(); })()`);
    await page.type(host);
  }
  await click(page, "Verbindung testen");
  await until(page, "document.querySelector('main [role=status]')?.innerText.includes('Anmeldung über IMAP funktioniert.') && document.querySelector('main [role=status]').innerText.includes('SMTP')");
  assert.equal(await ask(page, `${field("Benutzername")}.value`), "neu@example.org");
  await click(page, "Speichern");
  await until(page, `${at("/settings/accounts")} && button("neu@example.org bearbeiten") && !${dialog}`);
  const [created] = sent(api, "POST /accounts");
  assert.deepEqual([created.password, created.mail.email, created.dav], ["geheim", "neu@example.org", null]);
  assert.equal(sent(api, "POST /accounts")[0].enabled, true);
});

inBrowser("signing in at a provider leaves the page without a question", "/settings/accounts/new", wide, async (page, api) => {
  await until(page, field("Anbieter"));
  await pick(page, "Anbieter", await ask(page, `[...${field("Anbieter")}.options].find((o) => o.text === "Gmail").value`));
  await type(page, "E-Mail-Adresse", "neu@gmail.example");
  await click(page, "Mit Google anmelden");
  // Here, the provider's page leads back at once. That loads the page again.
  await page.until("location.pathname === '/settings/accounts' && document.querySelector('main ul')");
  await until(page, `${open("accounts")} && ${at("/settings/accounts")} && button("Personal bearbeiten")`);
  assert.deepEqual(page.questions(), []);
  assert.equal(sent(api, "POST /oauth/google/start")[0].email, "neu@gmail.example");
}, { google: [2] });

const code = `${dialog}?.querySelector("[data-code]")?.innerText`;
const questions = (api) => api.asked.filter((a) => a.startsWith("POST /oauth/code")).length;

inBrowser("signing in with a code", "/settings/accounts/new", wide, async (page, api) => {
  await until(page, field("Anbieter"));
  await pick(page, "Anbieter", await ask(page, `[...${field("Anbieter")}.options].find((o) => o.text.startsWith("Outlook.com")).value`));
  await type(page, "E-Mail-Adresse", "neu@outlook.example");
  await click(page, "Mit Microsoft anmelden");
  await until(page, `${code} === "ABCD2345E"`);
  assert.deepEqual(await ask(page, `(() => { const a = ${dialog}.querySelector("a"); return [a.href, a.target, a.rel, document.activeElement === a]; })()`), ["https://microsoft.example/link", "_blank", "noreferrer", true]);
  assert.match(await ask(page, `${dialog}.innerText`), /neu@outlook\.example[^]*gilt bis/);
  // A click next to it is easily made after coming back, and must not end it.
  await page.mouse(["down", 5, 5], ["up", 5, 5]);
  assert.equal(await ask(page, `!!${dialog}`), true);
  await until(page, `!${dialog} && ${at("/settings/accounts")} && document.body.innerText.includes("Du bist angemeldet.")`);
  assert.deepEqual(page.questions(), []);
  assert.equal(sent(api, "POST /oauth/microsoft/start")[0].email, "neu@outlook.example");
  // It has the answer, and asks no more.
  await new Promise((r) => setTimeout(r, 2500));
  assert.equal(questions(api), 3);
}, { microsoft: { ends: "well" } });

inBrowser("signing in again with a code, which is refused", "/settings/accounts", phone, async (page, api) => {
  await click(page, "Neu anmelden");
  await until(page, `${code} === "ABCD2345E"`);
  assert.equal(await ask(page, "document.documentElement.scrollWidth <= innerWidth"), true);
  await until(page, `${dialog}?.querySelector("[role=alert]")`);
  assert.equal(await ask(page, `!!${code}`), false);
  await page.press("Escape");
  await until(page, `!${dialog} && button("Neu anmelden")`);
  assert.deepEqual(sent(api, "POST /oauth/microsoft/start")[0], { accountId: 2 });
}, { microsoft: { accounts: [2], ends: "badly" } });

inBrowser("closing the code gives up", "/settings/accounts", wide, async (page, api) => {
  await click(page, "Neu anmelden");
  await until(page, `${code} === "ABCD2345E"`);
  await happens(() => questions(api) > 0);
  await page.press("Escape");
  await until(page, `!${dialog}`);
  await quiet(api); // one can be on its way
  const asked = questions(api);
  await new Promise((r) => setTimeout(r, 2500));
  assert.equal(questions(api), asked);
}, { microsoft: { accounts: [2], ends: "well" } });

inBrowser("deleting a passkey asks who is there", "/settings/security", wide, async (page, api) => {
  await click(page, "iPhone löschen");
  await until(page, "document.querySelector('main [role=alert] button')");
  await ask(page, "document.querySelector('main [role=alert] button').click()");
  await until(page, `${dialog}?.querySelector("input[type=password]")`);
  await ask(page, `${dialog}.querySelector("input[type=password]").focus()`);
  await page.type("geheim");
  await page.press("Enter");
  await until(page, `!${dialog} && !button("iPhone löschen") && button("Chrome, Linux löschen")`);
  assert.equal(sent(api, "POST /auth/confirm").length, 1);
}, { confirmFirst: true });

inBrowser("one's own password: twice the same, with the old one", "/settings/security", wide, async (page, api) => {
  const [old, first, again] = ["Altes Passwort", "Neues Passwort", "Neues Passwort noch einmal"];
  await click(page, "Passwort ändern");
  await until(page, `document.activeElement === ${field(old)}`);
  await type(page, old, "not the old one");
  await type(page, first, "short");
  await type(page, again, "short");
  await page.press("Enter");
  assert.equal(await ask(page, `${field(first)}.validity.tooShort`), true);
  await type(page, first, "a much longer one");
  await until(page, `${field(again)}.validationMessage === "Die beiden Passwörter sind nicht gleich."`);
  await type(page, again, "a much longer one");
  await until(page, `${field(again)}.validity.valid`);
  assert.deepEqual(sent(api, "POST /password"), []);
  await page.press("Enter");
  await until(page, "document.querySelector('main [role=alert]')?.innerText === 'Das ist nicht dein Passwort.'");
  assert.equal(await ask(page, `${field(old)}.value + ${field(first)}.value`), "a much longer one"); // only the wrong one is entered again

  await click(page, "Konten");
  await until(page, `${dialog}?.innerText.includes("Das neue Passwort ist noch nicht gespeichert.")`);
  await stay(page);
  await type(page, old, "geheim");
  await page.press("Enter");
  await until(page, "document.querySelector('main [role=status]')?.innerText.includes('Deine anderen Geräte wurden abgemeldet.')");
  assert.deepEqual(sent(api, "POST /password")[1], { old: "geheim", new: "a much longer one" });
  // The list says so, too, and this browser goes on.
  await until(page, "!button('iPhone, Safari abmelden') && !button('Überall sonst abmelden') && button('Passwort ändern')");
  await click(page, "Konten");
  await until(page, `${open("accounts")} && !${dialog}`);
});

inBrowser("one's own password: too many attempts", "/settings/security", phone, async (page) => {
  await click(page, "Passwort ändern");
  await type(page, "Altes Passwort", "geheim");
  await type(page, "Neues Passwort", "a much longer one");
  await type(page, "Neues Passwort noch einmal", "a much longer one");
  await page.press("Enter");
  await until(page, "document.querySelector('main [role=alert]')?.innerText === 'Zu viele Fehlversuche. Versuche es in 30 Sekunden noch einmal.'");
}, { tooManyAttempts: true });

inBrowser("without a key on the server, the accounts and the notifications say why", "/settings/accounts", wide, async (page) => {
  await until(page, "document.querySelector('main').innerText.includes('keinen geheimen Schlüssel')");
  assert.equal(await ask(page, "button('Konto hinzufügen').disabled"), true);
  await click(page, "Benachrichtigungen");
  await until(page, `${open("notifications")} && document.querySelector("main").innerText.includes("keine Benachrichtigungen schicken")`);
}, { secretKey: false });

inBrowser("every control has a name, and every note belongs to one", "/settings", wide, async (page) => {
  for (const path of [...Object.keys(areas), "accounts/1", "accounts/90", "accounts/new", "accounts/1/senders", "accounts/1/rules", "users/2", "users/new"]) {
    await ask(page, `(history.replaceState(null, "", "/settings/${path}"), dispatchEvent(new Event("popstate")))`);
    await until(page, `${at(`/settings/${path}`)} && document.querySelector("main :is(button, section p)")`);
    const nameless = await ask(page, `[...document.querySelectorAll("main :is(button, input, select, textarea, a[href])")].filter((el) => visible(el) && !(el.ariaLabel || el.innerText?.trim() || el.closest("label")?.innerText.trim())).map((el) => el.outerHTML.slice(0, 160))`);
    assert.deepEqual(nameless, [], path);
    const lost = await ask(page, `[...document.querySelectorAll("main [aria-describedby]")].filter((el) => !document.getElementById(el.getAttribute("aria-describedby"))?.innerText).length`);
    assert.equal(lost, 0, path);
  }
  await click(page, "Lesen und Schreiben");
  await until(page, field("Zurückholen nach dem Senden"));
  assert.ok(await ask(page, `document.getElementById(${field("Zurückholen nach dem Senden")}.getAttribute("aria-describedby")).innerText.startsWith("So lange wartet")`));
}, { notified: true });

for (const [name, size, least] of [["computers", wide, 44], ["phones", phone, 48]]) {
  inBrowser(`every target is large enough on ${name}`, "/settings", size, async (page) => {
    for (const path of ["", ...Object.keys(areas).map((id) => `/${id}`), "/accounts/1", "/accounts/90", "/accounts/1/senders", "/accounts/1/rules", "/users/1", "/users/2", "/users/new"]) {
      await ask(page, `(history.replaceState(null, "", "/settings${path}"), dispatchEvent(new Event("popstate")))`);
      await until(page, `${path ? "heading() !== 'Einstellungen' && " : ""}document.querySelector("main :is(button, label, section p)")`);
      assert.deepEqual(await ask(page, tooSmall(least)), [], path);
    }
  }, { notified: true, imageSenders: ["travel@example.org"], nameless: [3] });
}

inBrowser("a button in a notification that did not work: the page says so, in the language of the user", "/inbox/m/1001?failed=archive", wide, async (page) => {
  await until(page, `${notice}?.includes("Die Nachricht ist nicht archiviert") && location.search === "" && location.pathname === "/inbox/m/1001"`);
  await until(page, "document.body.innerText.includes('Hi everyone')");
});
});
