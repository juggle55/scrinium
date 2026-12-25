import assert from "node:assert/strict";
import test from "node:test";
import { readFileSync } from "node:fs";
import type { Mailbox, Role } from "./apiTypes.ts";
import { filterQueries, knownFilter } from "./filters.ts";
import { accountPath, breakpoints, chosenAccount, layoutOf, readPlace, showsChange, viewPath, views, type Layout, type Screen } from "./place.ts";

const mailbox = (id: number, accountId: number, role: Role): Mailbox => ({ id, accountId, role, name: role, delimiter: "/", unread: 0 });

test("addresses of the mail", () => {
  const all = { view: "inbox", account: 0 };
  assert.deepEqual(readPlace("/"), { part: "mail", list: all, path: "/", message: undefined });
  assert.deepEqual(readPlace("/m/7"), { part: "mail", list: all, path: "/", message: 7 }); // as in notifications
  assert.deepEqual(readPlace("/m/7/"), readPlace("/m/7"));
  assert.deepEqual(readPlace("/mailbox/5/m/7"), { part: "mail", list: { mailbox: 5 }, path: "/mailbox/5", message: 7 });
  assert.deepEqual(readPlace("/all/sent"), { part: "mail", list: { view: "sent", account: 0 }, path: "/all/sent", message: undefined });
  assert.deepEqual(readPlace("/all/sent/3/m/7"), { part: "mail", list: { view: "sent", account: 3 }, path: "/all/sent/3", message: 7 });
  assert.deepEqual(readPlace("/all/inbox"), readPlace("/"));
  assert.deepEqual(readPlace("/account/3"), { part: "mail", list: { waiting: 3 }, path: "/account/3", message: undefined });
  for (const page of ["/drafts", "/outbox", "/search", "/compose/4"]) {
    assert.deepEqual(readPlace(page), { part: "mail", path: page, message: undefined });
  }
  assert.deepEqual(readPlace("/search/m/7"), { part: "mail", path: "/search", message: 7 });
  // What is unknown shows the inboxes, as it always has.
  for (const unknown of ["/nonsense", "/all/nonsense", "/all/nonsense/3", "/mailbox/x", "/searching"]) {
    assert.deepEqual(readPlace(unknown).list, all, unknown);
  }
});

test("addresses of the other parts", () => {
  assert.equal(readPlace("/calendar/week/2026-12-24").part, "calendar");
  assert.equal(readPlace("/contacts/7").part, "contacts");
  assert.equal(readPlace("/settings").part, "settings");
  assert.equal(readPlace("/calendars").part, "mail");
});

test("every view has an address that leads back to it", () => {
  for (const view of views) {
    for (const account of [0, 3]) {
      assert.deepEqual(readPlace(viewPath(view, account)).list, { view, account });
    }
  }
});

test("the account that is chosen in the rail follows from the address", () => {
  const mailboxes = [mailbox(1, 10, "archive"), mailbox(2, 10, "inbox"), mailbox(3, 20, "sent")];
  assert.equal(chosenAccount({ mailbox: 1 }, mailboxes), 10);
  assert.equal(chosenAccount({ view: "sent", account: 20 }, mailboxes), 0); // still among all accounts
  assert.equal(chosenAccount({ waiting: 20 }, mailboxes), 20);
  assert.equal(chosenAccount({ mailbox: 9 }, mailboxes), 0);
  assert.equal(chosenAccount(undefined, mailboxes), 0);
  assert.equal(chosenAccount({ mailbox: 1 }, undefined), 0);
  assert.equal(accountPath(10, mailboxes), "/mailbox/2");
  assert.equal(accountPath(20, mailboxes), "/account/20"); // it has no inbox yet
});

test("which views a change in a folder concerns", () => {
  const concerned = (role: Role | undefined) => views.filter((v) => showsChange(v, [role])).join(" ");
  assert.equal(concerned("inbox"), "inbox starred");
  assert.equal(concerned(""), "starred");
  assert.equal(concerned("trash"), "trash");
  assert.equal(concerned("junk"), "junk");
  assert.equal(concerned(undefined), views.join(" ")); // a folder that is not known yet
  assert.equal(showsChange("sent", ["inbox", "sent"]), true);
  assert.equal(showsChange("sent", []), false);
});

test("what shows where", () => {
  const shown = (screen: Screen, part: "mail" | "settings", fills = false) => {
    const layout = layoutOf(screen, part, fills);
    return (Object.keys(layout) as (keyof Layout)[]).filter((k) => layout[k]).join(" ");
  };
  assert.equal(shown("wide", "mail"), "rail column both");
  assert.equal(shown("wide", "mail", true), "rail column both");
  assert.equal(shown("medium", "mail"), "rail drawer both");
  assert.equal(shown("phone", "mail"), "drawer bottom");
  assert.equal(shown("phone", "mail", true), "drawer"); // a message needs the bottom for itself
  assert.equal(shown("wide", "settings"), "rail both");
  assert.equal(shown("medium", "settings"), "rail both");
  assert.equal(shown("phone", "settings"), "drawer bottom");
});

test("the breakpoints are those of the style sheet", () => {
  const css = readFileSync(new URL("./index.css", import.meta.url), "utf8");
  assert.match(css, new RegExp(`--breakpoint-wide: ${breakpoints.wide}rem;`));
  assert.equal(breakpoints.medium, 48); // Tailwind's own "md"
});

test("filters that a page has stored", () => {
  assert.equal(knownFilter({ filter: "unread" }), "unread");
  assert.equal(knownFilter({ filter: "toString" as keyof typeof filterQueries }), undefined);
  assert.equal(knownFilter({}), undefined);
  assert.equal(knownFilter(null), undefined);
});
