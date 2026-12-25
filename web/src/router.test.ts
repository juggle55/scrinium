import test from "node:test";
import assert from "node:assert/strict";
import { closeDrawer, navigate, openDrawer, pageState, readLink } from "./router.ts";

test("addresses of notifications", () => {
  assert.deepEqual(readLink("/m/7"), { path: "/m/7", state: null });
  assert.deepEqual(readLink("/calendar/list/2026-12-24?event=9&key=20261224T090000Z"), {
    path: "/calendar/list/2026-12-24",
    state: { event: { id: 9, key: "20261224T090000Z" } },
  });
  for (const bad of ["?event=x", "?event=-1", "?event=1.5", "?signin"]) {
    assert.deepEqual(readLink(`/calendar/list/2026-12-24${bad}`).state, null);
  }
});

/** A browser with a history. Going back happens later there, but here at once. */
function fakeWindow(path: string) {
  const entries: { path: string; state: unknown }[] = [{ path, state: null }];
  let at = 0;
  const target = new EventTarget();
  const window = {
    location: { get pathname() { return entries[at].path; } },
    history: {
      get state() { return entries[at].state; },
      pushState(state: unknown, _: string, to = entries[at].path) { entries.splice(++at, Infinity, { path: to, state }); },
      replaceState(state: unknown, _: string, to = entries[at].path) { entries[at] = { path: to, state }; },
      back() { at = Math.max(0, at - 1); target.dispatchEvent(new Event("popstate")); },
    },
    dispatchEvent: (event: Event) => target.dispatchEvent(event),
  };
  Object.assign(globalThis, { window });
  return { entries, history: window.history, now: () => entries[at] };
}

test("the drawer is an entry in the history", () => {
  const browser = fakeWindow("/all/sent");
  navigate("/all/sent", { state: { filter: "unread" } });
  openDrawer();
  openDrawer(); // it is open already
  assert.equal(browser.entries.length, 3);
  assert.deepEqual(browser.now(), { path: "/all/sent", state: { filter: "unread", drawer: true } });
  assert.deepEqual(pageState(), { filter: "unread" });

  // Closing it, or the back button, leads to the page below as it was.
  closeDrawer();
  assert.deepEqual(browser.now(), { path: "/all/sent", state: { filter: "unread" } });
  closeDrawer(); // nothing is open
  assert.deepEqual(browser.now(), { path: "/all/sent", state: { filter: "unread" } });

  // What is chosen in it takes its place, so back leads to where it was opened.
  openDrawer();
  navigate("/mailbox/5");
  assert.deepEqual(browser.now(), { path: "/mailbox/5", state: null });
  assert.equal(pageState(), null);
  browser.history.back();
  assert.deepEqual(browser.now(), { path: "/all/sent", state: { filter: "unread" } });

  // An account shows its folders in the drawer, and closing leads to its inbox.
  openDrawer();
  navigate("/mailbox/9");
  openDrawer();
  closeDrawer();
  assert.deepEqual(browser.now(), { path: "/mailbox/9", state: null });
});
