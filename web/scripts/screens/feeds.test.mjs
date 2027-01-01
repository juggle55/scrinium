// Birthdays in the calendar, and calendars that come from an address. screens.test.mjs runs them,
// in the same process.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, happens, inBrowser, phone, quiet, tooSmall, until, wide } from "../browser.mjs";

const settings = "/settings/calendar";
const says = (text) => `document.querySelector("main").innerText.includes(${JSON.stringify(text)})`;
const dialog = "document.querySelector('dialog[open]')";
const choose = (page, element, value) => ask(page, `(() => {
  const field = ${element};
  Object.getOwnPropertyDescriptor(Object.getPrototypeOf(field), "value").set.call(field, ${JSON.stringify(value)});
  field.dispatchEvent(new Event(field.tagName === "SELECT" ? "change" : "input", { bubbles: true }));
})()`);
const check = (name) => `[...document.querySelectorAll("label")].filter(visible).find((l) => l.innerText.includes(${JSON.stringify(name)}))?.querySelector("input")`;
const sent = (api, what) => api.asked.filter((a) => a.startsWith(`${what} {`)).map((a) => JSON.parse(a.slice(a.indexOf("{"))));
const column = "all('nav').find((n) => n.getAttribute('aria-label') === 'Kalender')";

describe("birthdays and calendars from an address", { concurrency: 4 }, () => {
inBrowser("birthdays are turned on in the settings", settings, wide, async (page, api) => {
  await until(page, says("Geburtstage deiner Kontakte"));
  assert.equal(await ask(page, "!!document.querySelector('main select')"), false);
  await page.run(`${check("Geburtstage deiner Kontakte")}.click()`);
  await until(page, "document.querySelector('main select')");
  await choose(page, "document.querySelector('main select')", "dayBefore");
  await until(page, "document.querySelector('main select').value === 'dayBefore'");
  await happens(() => sent(api, "PATCH /calendars/birthdays").length > 1);
  assert.deepEqual(sent(api, "PATCH /calendars/birthdays"), [{ shown: true }, { remind: "dayBefore" }]);
});

inBrowser("a birthday has an age, does not move, and opens the contact", "/calendar/month/2027-03-10", wide, async (page, api) => {
  const birthday = "[...document.querySelectorAll('[data-view] [data-event^=\"0:\"]')][0]";
  await until(page, birthday);
  assert.match(await ask(page, `${birthday}.innerText`), / \(41\)$/);
  assert.match(await ask(page, `${birthday}.ariaLabel`), /14\. März 2027.*\(41\).*Geburtstage/);
  // The calendar can be hidden like any other.
  await quiet(api);
  const box = `${column}.querySelector("label[class*=flex-1]:has([title=Geburtstage]) input")`;
  await page.run(`${box}.click()`);
  await until(page, `!${birthday}`);
  await page.run(`${box}.click()`);
  await until(page, birthday);
  await page.run(`${birthday}.click()`);
  await until(page, "/^\\/contacts\\/\\d+$/.test(location.pathname)");
}, { birthdays: { shown: true } });

inBrowser("a calendar that is hidden and shown again at once is shown, also if the first request takes longer", "/calendar/month/2027-03-10", wide, async (page, api) => {
  const birthday = "document.querySelector('[data-view] [data-event^=\"0:\"]')";
  await until(page, birthday);
  await ask(page, `(() => {
    const { fetch } = window;
    let first = true;
    window.fetch = async (...request) => {
      if (first && /calendars\\/birthdays/.test(request[0].url ?? request[0])) {
        first = false;
        await new Promise((resolve) => setTimeout(resolve, 500));
      }
      return fetch(...request);
    };
    return 1;
  })()`);
  const box = `${column}.querySelector("label[class*=flex-1]:has([title=Geburtstage]) input")`;
  await page.run(`${box}.click()`);
  await until(page, `!${birthday}`);
  await page.run(`${box}.click()`);
  await until(page, birthday);
  await happens(() => sent(api, "PATCH /calendars/birthdays").length === 2);
  assert.deepEqual(sent(api, "PATCH /calendars/birthdays"), [{ hidden: true }, { hidden: false }]);
  await quiet(api);
  assert.ok(await ask(page, `!!${birthday}`));
}, { birthdays: { shown: true } });

inBrowser("what is changed right now does not go back for a moment, if something else makes the page load it again", "/calendar/month/2027-03-10", wide, async (page, api) => {
  const birthday = "document.querySelector('[data-view] [data-event^=\"0:\"]')";
  await until(page, birthday);
  await quiet(api);
  await ask(page, `(() => {
    const { fetch } = window;
    window.fetch = async (...request) => {
      if (/calendars\\/birthdays/.test(request[0].url ?? request[0])) {
        await new Promise((resolve) => (window.go = resolve));
      }
      return fetch(...request);
    };
    return 1;
  })()`);
  await page.run(`${column}.querySelector("label[class*=flex-1]:has([title=Geburtstage]) input").click()`);
  await until(page, `!${birthday} && window.go`);
  await ask(page, `(window.back = false, new MutationObserver(() => (window.back ||= !!${birthday})).observe(document.body, { childList: true, subtree: true }), 1)`);
  const before = api.asked.length;
  api.publish("calendar.changed", {});
  await happens(() => api.asked.slice(before).some((a) => a.startsWith("GET /calendar/events")));
  await quiet(api);
  assert.equal(await ask(page, "window.back"), false);
  await page.run("window.go()");
  await happens(() => sent(api, "PATCH /calendars/birthdays").length === 1);
  await quiet(api);
  assert.deepEqual(await ask(page, `[window.back, !!${birthday}]`), [false, false]);
}, { birthdays: { shown: true } });

inBrowser("without a year there is no age, and a changed contact changes the calendar", "/calendar/day/2027-05-02", wide, async (page, api) => {
  const titles = "[...document.querySelectorAll('[data-view] [data-event^=\"0:\"]')].map((e) => e.innerText).join()";
  await until(page, `${titles} !== ""`);
  assert.doesNotMatch(await ask(page, titles), /\(/);
  api.contacts.find((c) => c.birthday === "--05-02").birthday = "";
  api.publish("contacts.changed", {});
  await until(page, `${titles} === ""`);
}, { birthdays: { shown: true } });

inBrowser("subscribing to a calendar", settings, wide, async (page, api) => {
  await click(page, "Kalender abonnieren");
  await until(page, `document.activeElement.closest("dialog") && document.activeElement.tagName === "INPUT"`);
  await page.type("http://holidays.example.org/a.ics");
  await click(page, "Weiter");
  await until(page, `${dialog}.innerText.includes("https:// oder webcal://")`);
  await choose(page, `${dialog}.querySelector("input")`, "https://holidays.example.org/a.ics");
  await click(page, "Weiter");
  await until(page, `${dialog}.innerText.includes("12 Termine bei holidays.example.org.") && ${dialog}.innerText.includes("1 Termin ist beschädigt")`);
  assert.equal(await ask(page, `${dialog}.querySelector("input").value`), "School holidays");
  await choose(page, `${dialog}.querySelector("input")`, "Schulferien");
  await click(page, "Abonnieren");
  await until(page, `!${dialog} && ${says("Schulferien")} && ${says("Von holidays.example.org. Zuletzt geladen:")}`);
  assert.deepEqual(sent(api, "POST /calendars/subscriptions").map((b) => [b.address, b.name]), [["https://holidays.example.org/a.ics", "Schulferien"]]);
  // It is not among those of the server.
  assert.equal(await ask(page, `all("section[aria-label=Kalender] li").some((l) => l.innerText.includes("Schulferien"))`), false);
});

inBrowser("changing and ending a subscription, from the column of the calendar", "/calendar/week/2026-12-24", wide, async (page, api) => {
  const event = "document.querySelector('[data-view] [data-event=\"950:\"]')";
  await until(page, event);
  await click(page, "Kalender School holidays ändern");
  await until(page, `${dialog}?.innerText.includes("holidays.example.org")`);
  await page.run(`${check("An seine Termine erinnern")}.click()`);
  await click(page, "Speichern");
  await until(page, `!${dialog}`);
  assert.deepEqual(sent(api, "PATCH /calendars/subscriptions/60"), [{ remind: true }]);
  // The dialog shows what the list knows when it opens.
  await until(page, "(import('/src/session.ts').then((m) => (window.known = JSON.stringify(m.queryClient.getQueryData(['calendars'])))), window.known?.includes('\"remind\":true'))");
  await click(page, "Kalender School holidays ändern");
  await until(page, `${check("An seine Termine erinnern")}?.checked`);
  await click(page, "Abo beenden");
  await until(page, `${dialog}?.innerText.includes("brauchst du seine Adresse")`);
  await page.run(`[...${dialog}.querySelectorAll("button")].find((b) => b.innerText === "Abo beenden").click()`);
  await until(page, `!${event} && document.body.innerText.includes("Kalender „School holidays“ entfernt")`);
}, { subscribed: "works" });

inBrowser("a calendar that cannot be loaded any more says since when", "/calendar/week/2026-12-24", wide, async (page) => {
  await until(page, `${column}?.innerText.includes("Lässt sich nicht laden. Stand: ")`);
  await ask(page, `(history.pushState(null, "", "${settings}"), dispatchEvent(new Event("popstate")))`);
  await until(page, `${says("holidays.example.org antwortet nicht.")} && ${says("2 Termine sind beschädigt")}`);
}, { subscribed: "fails" });

inBrowser("the calendar without a calendar server", "/calendar/week/2026-12-24", wide, async (page) => {
  await until(page, "document.querySelector('[data-view] [data-event=\"950:\"]')");
  assert.equal(await ask(page, "!!button('Neuer Termin')"), false);
  await click(page, "Kalender abonnieren"); // in the row of the other calendars
  await until(page, `${dialog}?.innerText.includes("Adresse des Kalenders")`);
}, { login: false, received: [], subscribed: "works" });

inBrowser("the dialog for a new calendar leads to the one for an address", "/calendar/week/2026-12-24", wide, async (page) => {
  await click(page, "Neuer Kalender");
  await click(page, "Oder einen Kalender von einer Adresse");
  await until(page, `${dialog}?.innerText.includes("Adresse des Kalenders")`);
});

for (const [name, size] of [["a phone", phone], ["a small phone", { width: 320, height: 640 }], ["a computer", wide]]) {
  inBrowser(`everything fits and is large enough on ${name}`, settings, size, async (page) => {
    await until(page, says("Von holidays.example.org"));
    const least = size.width < 768 ? 48 : 44;
    const good = async (what) => {
      assert.deepEqual(await ask(page, tooSmall(least)), [], what);
      assert.equal(await ask(page, "document.documentElement.scrollWidth <= innerWidth"), true, what);
    };
    await ask(page, "button('Kalender abonnieren').scrollIntoView({ block: 'center' })");
    await good("settings");
    await page.run("button('Kalender School').click()");
    await until(page, dialog);
    assert.ok(await ask(page, `${dialog}.scrollWidth <= ${dialog}.clientWidth + 1`));
  }, { subscribed: "fails", long: true, birthdays: { shown: true, remind: "day" } });
}
});
