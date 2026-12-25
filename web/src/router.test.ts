import test from "node:test";
import assert from "node:assert/strict";
import { closeDrawer, holdPage, leave, navigate, openDrawer, pageState, readLink } from "./router.ts";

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
      go(by: number) { at = Math.min(entries.length - 1, Math.max(0, at + by)); target.dispatchEvent(new Event("popstate")); },
      back() { this.go(-1); },
    },
    addEventListener: target.addEventListener.bind(target),
    removeEventListener: target.removeEventListener.bind(target),
    dispatchEvent: (event: Event) => target.dispatchEvent(event),
  };
  Object.assign(globalThis, { window });
  /** Without the number that each entry has. */
  const now = () => {
    const { at: _, ...state } = (entries[at].state ?? {}) as { at?: number };
    return { path: entries[at].path, state: Object.keys(state).length > 0 ? state : null };
  };
  return { entries, history: window.history, now, unload: () => !target.dispatchEvent(new Event("beforeunload", { cancelable: true })) };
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

test("a page that would lose something asks before it is left", () => {
  const browser = fakeWindow("/");
  ["/a", "/b", "/form", "/after"].forEach((path) => navigate(path));
  browser.history.back();
  const path = () => browser.now().path;
  let answer: (() => void) | undefined;
  const hold = () => holdPage((go) => (answer = go));
  /** Whether it asks, and stays where it is meanwhile. */
  const asks = (what: () => void) => {
    answer = undefined;
    what();
    return !!answer && path() === "/form";
  };

  let release = hold();
  assert.equal(browser.unload(), true);
  assert.ok(asks(() => navigate("/elsewhere")));
  assert.ok(asks(() => browser.history.back()));
  assert.ok(asks(() => browser.history.go(1)));
  // The answer leads to where the user wanted to go, and nothing asks there.
  assert.ok(asks(() => browser.history.go(-2)));
  answer!();
  assert.equal(path(), "/a");
  assert.equal(browser.unload(), false);
  assert.ok(!asks(() => browser.history.go(2)));
  release(); // too late, and harmless
  assert.equal(path(), "/form");

  // After saving, nothing asks any more.
  release = hold();
  release();
  let left = false;
  leave(() => (left = true));
  assert.ok(left);
  assert.ok(!asks(() => navigate("/elsewhere")));
  assert.equal(path(), "/elsewhere");
});
