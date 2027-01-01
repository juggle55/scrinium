// The form for writing in a real browser: nothing that was written is lost, whatever leads
// away from it. Part of screens.test.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, happens, inBrowser, phone, quiet, until, wide } from "../browser.mjs";
import { alert, answer, atOnce, choose, closeForm, field, hasAsked, loaded, never, notice, path, stored, words } from "../writing.mjs";

const logIn = async (page) => {
  await until(page, "document.querySelector('input[type=password]')");
  await ask(page, "all('input')[0].focus()");
  await page.type("robin");
  await ask(page, "document.querySelector('input[type=password]').focus()");
  await page.type("made up");
  await page.press("Enter");
};

describe("the form for writing", { concurrency: 4 }, () => {
// --- nothing is lost -----------------------------------------------------------------

/** What leads away from the form, and where. The form was opened from /m/1001. */
const ways = {
  "another message": [(page) => ask(page, "document.querySelector('li[data-message=\"1002\"] button').click()"), "/m/1002"],
  "a folder": [(page) => ask(page, "folders().querySelector('span[title=\"Gesendet\"]').closest('button').click()"), "/all/sent"],
  "another part": [(page) => click(page, "Kalender"), "/calendar/week/2026-12-24"],
  "the search": [(page) => click(page, "Alles durchsuchen"), "/search"],
  "a new message": [(page) => click(page, "Neue Nachricht"), "/compose/2"],
  "its button": [(page) => closeForm(page), "/m/1001"],
  "going back": [(page) => page.run("history.back()"), "/m/1001"],
  "going back twice": [(page) => page.run("history.go(-2)"), "/"],
  "going forward": [(page) => page.run("history.forward()"), "/all/archive"],
};
for (const [how, [leave, to]] of Object.entries(ways)) {
  /** The form with a page before and after it in the history. */
  const start = async (page) => {
    await until(page, loaded);
    await ask(page, "document.querySelector('li[data-message=\"1001\"] button').click()");
    await answer(page, { type: "" });
    if (how === "going forward") {
      await ask(page, "folders().querySelector('span[title=\"Archiv\"]').closest('button').click()");
      await until(page, path("/all/archive"));
      await page.run("history.back()");
      await until(page, `document.activeElement === ${field}`);
    }
    await page.type(words);
  };
  inBrowser(`leaving with ${how} stores the text`, "/", { ...wide, ...never }, async (page, api) => {
    await start(page);
    await leave(page);
    await until(page, path(to));
    await stored(page, api);
    // The server has it a moment before the page knows. Going back also passes the other page once, before the form is stored.
    await until(page, `${path(to)} && !${field}?.value.includes(${JSON.stringify(words)})`);
    // The server may copy it to the mail server now.
    await until(page, "true");
    // Whoever has closed it knows. Otherwise a button leads back.
    if (how !== "its button") {
      await until(page, `${notice}.includes("Entwurf gespeichert")`);
      await click(page, "Weiterschreiben");
      await until(page, `${field}?.value.startsWith(${JSON.stringify(words)})`);
      await until(page, `document.activeElement === ${field} && ${field}.selectionStart === ${words.length}`); // where it was
      assert.equal(await ask(page, "/\\/compose\\/1$/.test(location.pathname)"), true);
    }
    assert.deepEqual(page.questions(), []);
  });
  inBrowser(`without the server, ${how} does not close the form`, "/", { ...wide, ...never }, async (page, api) => {
    await start(page);
    api.setDown(true);
    await leave(page);
    await until(page, `${alert}?.innerText.includes("noch nicht gespeichert")`);
    assert.equal(await ask(page, "location.pathname"), "/compose/1");
    assert.equal(await ask(page, `${field}.value.startsWith(${JSON.stringify(words)})`), true);
    assert.ok(await ask(page, `${alert}.innerText.includes("Der Scrinium-Server ist nicht erreichbar")`));
    assert.equal(api.drafts[0].text.includes(words), false);
    api.setDown(false);
    await click(page, "Noch einmal versuchen");
    await until(page, path(to));
    await stored(page, api);
    assert.deepEqual(page.questions(), []);
  });
}

inBrowser("the back gesture of a phone stores the text and closes the form, and never asks", "/", { ...phone, ...never }, async (page, api) => {
  await until(page, loaded);
  await click(page, "Schreiben");
  await until(page, "document.activeElement.ariaLabel === 'An'");
  await ask(page, `(${field}.focus(), 1)`);
  await page.type(words);
  await page.run("history.back()");
  await until(page, `${path("/")} && ${loaded}`);
  await stored(page, api);
  await click(page, "Weiterschreiben");
  await until(page, `${field}?.value.startsWith(${JSON.stringify(words)})`);
  await page.type("More. ");
  api.setDown(true);
  await page.run("history.back()");
  await until(page, `${alert}?.innerText.includes("noch nicht gespeichert")`);
  assert.ok(await ask(page, `${field}.value.startsWith(${JSON.stringify(`${words}More.`)})`));
  api.setDown(false);
  await page.run("history.back()");
  await until(page, path("/"));
  await stored(page, api, 1, "More.");
  assert.deepEqual(page.questions(), []);
  assert.equal(await ask(page, "!!document.querySelector('dialog[open]')"), false);
});

inBrowser("leaving all the same keeps the text, and stores it once the server is back", "/m/1001", { ...wide, ...never }, async (page, api) => {
  await answer(page);
  api.setDown(true);
  await ask(page, "document.querySelector('li[data-message=\"1002\"] button').click()");
  await click(page, "Trotzdem verlassen");
  await until(page, path("/m/1002"));
  await until(page, `${notice}.includes("nur in diesem Fenster")`);
  // The form can be opened again without the server.
  await click(page, "Weiterschreiben");
  await until(page, `${field}?.value.startsWith(${JSON.stringify(words)})`);
  await page.type(" Nor must this. ");
  await closeForm(page);
  await click(page, "Trotzdem verlassen");
  await until(page, path("/m/1002"));
  await page.reloadAndStay(); // the browser asks although no form is open
  api.setDown(false);
  await page.run("dispatchEvent(new Event('online'))");
  await stored(page, api, 1, "Nor must this.");
});

inBrowser("a form that is opened again in the moment it is left has the text", "/m/1001", { ...wide, ...never }, async (page, api) => {
  await answer(page);
  api.setDown(true);
  await ask(page, "document.querySelector('li[data-message=\"1002\"] button').click()");
  await until(page, "button('Trotzdem verlassen')");
  // Before the browser does anything else.
  await ask(page, `(new MutationObserver((_, seen) => {
    const again = document.querySelector("[role=status].fixed") && [...document.querySelectorAll("[role=status].fixed button")].find((b) => b.innerText === "Weiterschreiben");
    if (again) {
      seen.disconnect();
      again.click();
      window.again = true;
    }
  }).observe(document.body, { childList: true, subtree: true }), 1)`);
  await click(page, "Trotzdem verlassen");
  await until(page, `window.again && ${path("/compose/1")} && ${field}`);
  assert.ok((await ask(page, `${field}.value`)).startsWith(words));
  await ask(page, `(${field}.focus(), ${field}.setSelectionRange(0, 0), 1)`);
  await page.type("More. ");
  api.setDown(false);
  await page.run("dispatchEvent(new Event('online'))");
  await stored(page, api, 1, `More. ${words}`);
});

inBrowser("what is written while it is being stored is stored as well", "/m/1001", { ...wide, ...never }, async (page, api) => {
  await answer(page);
  const go = api.slowDown();
  await page.run("history.back()");
  await until(page, `document.querySelector('[data-state]').innerText.includes("Speichert") && ${path("/compose/1")}`);
  await page.type("And something else. ");
  go();
  await until(page, path("/m/1001"));
  await stored(page, api, 1, `${words}And something else.`);
});

inBrowser("a reload right after typing keeps the text and the place", "/mailbox/100", { ...wide, ...never }, async (page, api) => {
  await until(page, loaded);
  await ask(page, "document.querySelector('li[data-message=\"1001\"] button').click()");
  await answer(page);
  await page.reloadAndStay();
  assert.deepEqual(page.questions(), ["beforeunload"]); // in the browser's words
  assert.ok(await ask(page, `${field}.value.startsWith(${JSON.stringify(words)})`));
  await page.type("More. ");
  await page.reload();
  await until(page, `${field}?.value.startsWith(${JSON.stringify(`${words}More.`)})`);
  await stored(page, api, 1, "More.");
  assert.equal(await ask(page, "location.pathname"), "/mailbox/100/compose/1");
  assert.equal(await ask(page, "current(folders())"), "Posteingang");
  await closeForm(page);
  await until(page, path("/mailbox/100/m/1001"));
  await page.run("history.back()");
  await until(page, path("/mailbox/100"));
});

inBrowser("a reload without the server keeps the text until it is back", "/m/1001", { ...wide, ...never }, async (page, api) => {
  await answer(page);
  api.setDown(true);
  await page.reload();
  await until(page, "document.body.innerText.includes('nicht erreichbar')");
  assert.deepEqual(page.questions(), ["beforeunload"]);
  api.setDown(false);
  await page.reload();
  await until(page, `${field}?.value.startsWith(${JSON.stringify(words)})`);
  await stored(page, api);
  // Nothing of it stays on the device.
  await until(page, "sessionStorage.length === 0");
});

inBrowser("closing the window right after typing stores the text", "/m/1001", { ...wide, ...never }, async (page, api) => {
  await answer(page);
  await page.closeWindow();
  await stored(page, api);
  await hasAsked(page);
});

inBrowser("closing the window without the server asks first", "/m/1001", { ...wide, ...never }, async (page, api) => {
  await answer(page);
  api.setDown(true);
  await page.closeWindow({ stay: true });
  await until(page, `document.querySelector('[data-state]').dataset.state === "failed"`);
  await hasAsked(page);
  assert.ok(await ask(page, `${field}.value.startsWith(${JSON.stringify(words)})`));
});

inBrowser("switching to another app stores the text", "/m/1001", { ...phone, ...never }, async (page, api) => {
  await answer(page);
  await page.run("Object.defineProperty(document, 'visibilityState', { get: () => 'hidden', configurable: true }); document.dispatchEvent(new Event('visibilitychange'))");
  await stored(page, api);
});

inBrowser("logging out right after typing stores the text first", "/m/1001", { ...wide, ...never }, async (page, api) => {
  await answer(page);
  await click(page, "Menü");
  await click(page, "robin abmelden");
  await until(page, "document.querySelector('input[type=password]')");
  await stored(page, api);
  assert.equal(await page.run("sessionStorage.length"), 0);
});

inBrowser("without the server, logging out does not close the form", "/m/1001", { ...wide, ...never }, async (page, api) => {
  await answer(page);
  api.setDown(true);
  await click(page, "Menü");
  await click(page, "robin abmelden");
  await until(page, `${alert}?.innerText.includes("noch nicht gespeichert")`);
  // Even whoever insists stays logged in, because the text would be lost.
  await click(page, "Trotzdem verlassen");
  await until(page, `${notice}.includes("noch angemeldet")`);
  assert.ok(await ask(page, `${field}.value.startsWith(${JSON.stringify(words)})`));
  await ask(page, `${field}.focus()`); // the menu has it since it was closed
  await page.type("More. ");
  api.setDown(false);
  await page.run("history.back()"); // it is held again
  await until(page, path("/m/1001"));
  await stored(page, api, 1, "More.");
});

/** Goes back. The page comes to the form again, and then asks: at the nth of these steps, nobody is logged in any more. */
const leaveAndNotice = async (page, api, nth) => {
  await page.run(`import('/src/session.ts').then((m) => {
    let n = 0;
    window.beforePopstate = () => ++n === ${nth} && m.setUser(null);
    history.back();
  })`);
  // Not before: the answer to a request that is still on its way would close the form too early.
  await until(page, "document.querySelector('input[type=password]')");
  api.endSession({ silently: true });
};
for (const [how, end] of Object.entries({
  "is ended from elsewhere": (page, api) => api.endSession(),
  "has ended, and only storing notices it": async (page, api) => {
    // Other requests may still be on their way. None of them can be first while this one waits.
    const go = api.slowDown();
    await page.run("history.back()");
    await until(page, `document.querySelector('[data-state]').innerText.includes("Speichert")`);
    api.endSession({ silently: true });
    go();
  },
  "has ended, and something else notices it on the way back to the form": (page, api) => leaveAndNotice(page, api, 1),
  "has ended, and something else notices it before storing": (page, api) => leaveAndNotice(page, api, 2),
})) {
  // This listener is there before those of the page, and so it is called first.
  const before = `${never.before} addEventListener("popstate", () => window.beforePopstate?.());`;
  inBrowser(`the text is still there when the session ${how}`, "/m/1001", { ...wide, before }, async (page, api) => {
    await answer(page);
    await end(page, api);
    await until(page, "document.querySelector('input[type=password]')");
    assert.equal(await page.run("sessionStorage.length"), 0);
    assert.equal(await page.run("document.body.innerText.includes('get lost')"), false);
    await page.reloadAndStay();
    await logIn(page);
    await until(page, `${field}?.value.startsWith(${JSON.stringify(words)})`);
    await stored(page, api);
  });
}

// The components hear a moment after the page that nobody is logged in. Here that moment lasts until the browser has gone back.
const late = `${never.before} {
  const { setTimeout } = window;
  const waiting = [];
  window.setTimeout = (run, ms, ...more) => (window.holding && !ms ? waiting.push(run) : setTimeout(run, ms, ...more));
  window.goOn = () => { window.holding = false; waiting.splice(0).forEach((run) => run()); };
}`;
inBrowser("the text is still there when asking who is logged in notices the end of the session, and the user goes back", "/m/1001", { ...wide, before: late }, async (page, api) => {
  await answer(page);
  await quiet(api);
  // From now on, because another request can notice it before the one below.
  await page.run(`import('/src/session.ts').then(({ queryClient, meKey }) => {
    const end = queryClient.getQueryCache().subscribe(({ query }) => {
      if (query.queryKey[0] === meKey[0] && query.state.data === null) {
        end();
        window.holding = true;
        document.execCommand("insertText", false, "x"); // draws the form once more
        addEventListener("popstate", () => (window.wentBack = true), { once: true });
        history.back();
      }
    });
  })`);
  api.endSession({ silently: true });
  await page.run("import('/src/session.ts').then(({ queryClient, meKey }) => void queryClient.refetchQueries({ queryKey: meKey }))");
  await until(page, "window.wentBack");
  await until(page, path("/compose/1"));
  await page.run("goOn()");
  await logIn(page);
  await until(page, `${field}?.value.startsWith(${JSON.stringify(words)})`);
  await stored(page, api);
});

inBrowser("the text is stored after logging in again, also if its form is not open any more", "/m/1001", { ...wide, ...never }, async (page, api) => {
  await answer(page);
  api.endSession();
  await until(page, "document.querySelector('input[type=password]')");
  await page.run("history.back()"); // nothing holds the login page
  await until(page, path("/m/1001"));
  await logIn(page);
  await stored(page, api);
});

inBrowser("what could not be stored does not stay on the device after the session has ended", "/m/1001", { ...wide, ...never }, async (page, api) => {
  const kept = "sessionStorage.getItem('scrinium-unsaved')";
  await answer(page);
  api.setDown(true);
  await page.run("history.back()");
  await until(page, `${kept}?.includes(${JSON.stringify(words)})`);
  api.endSession({ silently: true });
  api.setDown(false);
  // A request that has nothing to do with the text notices it.
  await page.run("import('/src/session.ts').then((m) => m.queryClient.refetchQueries({ queryKey: ['mailboxes'] }))");
  await until(page, "document.querySelector('input[type=password]')");
  await until(page, `${kept} === null`);
  await logIn(page);
  await until(page, `${field}?.value.startsWith(${JSON.stringify(words)})`);
  await stored(page, api);
});

inBrowser("what a page has kept over a reload goes when nobody is logged in any more", "/m/1001", { ...wide, ...atOnce }, async (page, api) => {
  const kept = "sessionStorage.getItem('scrinium-unsaved')";
  await until(page, loaded);
  api.endSession({ silently: true });
  await page.run(`sessionStorage.setItem('scrinium-unsaved', JSON.stringify({ user: "robin", texts: [[1, { text: "made up" }]] }))`);
  await page.reload();
  await until(page, "document.querySelector('input[type=password]')");
  await until(page, `${kept} === null`);
});

inBrowser("loading a new version stores the text first", "/m/1001", { ...wide, ...never }, async (page, api) => {
  await answer(page);
  await page.run("window.old = true; import('/src/install.ts').then((m) => m.newVersion.set(true))");
  const button = await ask(page, "1") && "document.querySelector('p[role=status] button')";
  await until(page, button);
  await page.run(`${button}.click()`);
  await until(page, `!window.old && ${field}?.value.startsWith(${JSON.stringify(words)})`);
  await stored(page, api);
  assert.deepEqual(page.questions(), []);
});

inBrowser("what is written is stored by itself, and again when the server is back", "/m/1001", { ...wide, ...atOnce }, async (page, api) => {
  const state = "document.querySelector('[data-state]').dataset.state";
  const said = "document.querySelector('[data-state]').nextElementSibling.innerText";
  await answer(page, { type: "" });
  assert.equal(await ask(page, said), "");
  await page.type(words);
  await stored(page, api);
  await until(page, `${state} === "saved" && ${said} === "Gespeichert"`);
  api.setDown(true);
  await page.type("More. ");
  await until(page, `${state} === "failed" && ${said}.includes("neuer Versuch")`);
  api.setDown(false);
  await stored(page, api, 1, "More.");
  await until(page, `${state} === "saved" && ${said} === "Gespeichert"`);
});

inBrowser("a text that the server refuses stays, and says why", "/m/1001", { ...wide, ...never }, async (page, api) => {
  await answer(page);
  const subject = "document.querySelector('input[aria-label=Betreff]')";
  await ask(page, `${subject}.select()`);
  await page.type("x".repeat(1001));
  await page.run("history.back()");
  await until(page, `${alert}?.innerText.includes("noch nicht gespeichert")`);
  assert.equal(await ask(page, "!!button('Trotzdem verlassen')"), false);
  await ask(page, `${subject}.select()`);
  await page.type("Short");
  await page.run("history.back()");
  // The address is already this one while the browser is on its way back to the form.
  await until(page, `${path("/m/1001")} && !${field}`);
  assert.equal(api.drafts[0].subject, "Short");
});

// --- files ---------------------------------------------------------------------------

inBrowser("files are attached, also when the form is left meanwhile", "/m/1001", { ...wide, ...never }, async (page, api) => {
  await answer(page, { type: "" });
  const go = api.slowDown();
  await choose(page, ["Recipe.pdf", "List.txt"]);
  await until(page, "document.querySelectorAll('[data-compose] [role=progressbar]').length === 2 && !button('Dateien anhängen').disabled");
  assert.equal(await ask(page, "button('Senden').disabled"), true);
  await page.press("Enter", { ctrl: true });
  assert.equal(api.queued.size, 0);
  await page.reloadAndStay(); // the browser asks: files on their way would be lost
  await click(page, "List.txt entfernen");
  await until(page, "document.querySelectorAll('[data-compose] [role=progressbar]').length === 1");
  await click(page, "Menü");
  await click(page, "robin abmelden");
  await until(page, `${notice}.includes("noch Dateien hochgeladen")`);
  await closeForm(page);
  await until(page, path("/m/1001"));
  go();
  await until(page, "button('Antworten')");
  const end = Date.now() + 30_000;
  while (api.drafts[0].attachments.length === 0 && Date.now() < end) {
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
  assert.deepEqual(api.drafts[0].attachments.map((a) => a.name), ["Recipe.pdf"]);
  await page.run("history.forward()");
  await until(page, "button('Recipe.pdf entfernen')");
  await click(page, "Recipe.pdf entfernen");
  await until(page, "!button('Recipe.pdf entfernen')");
  assert.equal(api.drafts[0].attachments.length, 0);
});

inBrowser("files can be dropped anywhere on the form, and nowhere else", "/m/1001", { ...wide, ...never }, async (page, api) => {
  await answer(page, { type: "" });
  const drag = (type, on, more = "") =>
    ask(page, `(() => {
      const data = new DataTransfer();
      data.items.add(new File(["made up"], "Photo.png"));
      const event = new DragEvent(${JSON.stringify(type)}, { dataTransfer: data, bubbles: true, cancelable: true, ${more} });
      return !${on}.dispatchEvent(event);
    })()`);
  const overlay = "!!document.querySelector('[data-drop]')";
  await drag("dragenter", "document.querySelector('[data-compose] [role=toolbar]')");
  await until(page, overlay);
  await drag("dragleave", "document.querySelector('[data-compose] form')", "relatedTarget: document.querySelector('[data-list]')");
  await until(page, `!${overlay}`);
  // Next to the form, the browser would open the file instead of Scrinium.
  assert.equal(await drag("dragover", "document.querySelector('[data-list]')"), true);
  assert.equal(await drag("drop", "document.querySelector('[data-list]')"), true);
  assert.equal(api.asked.some((a) => a.startsWith("POST /uploads")), false);
  await drag("dragenter", field);
  await until(page, overlay);
  assert.equal(await drag("drop", field), true);
  await until(page, `!${overlay} && button('Photo.png entfernen')`);
  await happens(() => api.drafts[0].attachments.length > 0);
  assert.deepEqual(api.drafts[0].attachments.map((a) => a.name), ["Photo.png"]);
});

inBrowser("too many bytes are not attached", "/m/1001", { ...wide, ...never }, async (page, api) => {
  await answer(page, { type: "" });
  // Without the limit, only the server would refuse them.
  await until(page, "(import('/src/session.ts').then((m) => (window.limit = m.queryClient.getQueryData(['status'])?.maxUploadBytes)), window.limit)");
  await ask(page, `(() => {
    const data = new DataTransfer();
    data.items.add(new File([new Uint8Array(25_000_001)], "Movie.mp4"));
    const input = document.querySelector('[data-compose] input[type=file]');
    input.files = data.files;
    input.dispatchEvent(new Event("change", { bubbles: true }));
  })()`);
  await until(page, `${alert}?.innerText.includes("höchstens 25 MB")`);
  assert.equal(api.asked.some((a) => a.startsWith("POST /uploads")), false);
});
});
