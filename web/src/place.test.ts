import assert from "node:assert/strict";
import test from "node:test";
import { readFileSync } from "node:fs";
import type { Mailbox, Role } from "./apiTypes.ts";
import { filterQueries, knownFilter } from "./filters.ts";
import { accountPath, besideForm, besideList, breakpoints, chosenAccount, draftPath, layoutOf, leastList, listWidth, readPlace, showsChange, viewPath, views, type Layout, type Open, type Part, type Screen } from "./place.ts";
import { areas, areasOf, type Area } from "./settings/areas.ts";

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
  for (const page of ["/drafts", "/outbox", "/later", "/search"]) {
    assert.deepEqual(readPlace(page), { part: "mail", path: page, message: undefined });
  }
  assert.deepEqual(readPlace("/search/m/7"), { part: "mail", path: "/search", message: 7 });
  // What is unknown shows the inboxes, as it always has.
  for (const unknown of ["/nonsense", "/all/nonsense", "/all/nonsense/3", "/mailbox/x", "/searching"]) {
    assert.deepEqual(readPlace(unknown).list, all, unknown);
  }
});

test("the form for writing keeps the place it was opened from", () => {
  for (const [from, to, beside] of [
    ["/", "/compose/7", "/"],
    ["/m/9", "/compose/7", "/"],
    ["/mailbox/5/m/9", "/mailbox/5/compose/7", "/mailbox/5"],
    ["/all/sent/3", "/all/sent/3/compose/7", "/all/sent/3"],
    ["/search/m/9/", "/search/compose/7", "/search"],
    ["/drafts", "/drafts/compose/7", "/drafts"],
    ["/outbox", "/outbox/compose/7", "/outbox"],
    ["/later", "/later/compose/7", "/later"],
    ["/contacts/3", "/contacts/3/compose/7", "/contacts/3"],
    ["/calendar/week/2026-12-24", "/calendar/week/2026-12-24/compose/7", "/calendar/week/2026-12-24"],
    ["/settings/accounts/3", "/settings/accounts/3/compose/7", "/settings/accounts/3"],
    ["/mailbox/5/compose/6", "/mailbox/5/compose/7", "/mailbox/5"], // a new one instead of the open one
  ]) {
    assert.equal(draftPath(from, 7), to, from);
    assert.equal(besideForm(to), beside);
    assert.deepEqual(readPlace(to), { ...readPlace(beside), draft: 7 });
    assert.deepEqual(readPlace(`${to}/`), readPlace(to));
  }
  assert.equal(besideForm("/mailbox/5/m/9"), "/mailbox/5/m/9");
  assert.equal(readPlace("/compose/x").draft, undefined);
});

test("addresses of the other parts", () => {
  assert.equal(readPlace("/calendar/week/2026-12-24").part, "calendar");
  assert.deepEqual(readPlace("/contacts"), { part: "contacts", path: "/contacts" });
  assert.deepEqual(readPlace("/contacts/7"), { part: "contacts", path: "/contacts", contact: 7 });
  assert.deepEqual(readPlace("/contacts/7/"), readPlace("/contacts/7"));
  assert.deepEqual(readPlace("/contacts/x"), readPlace("/contacts"));
  assert.deepEqual(readPlace("/contacts/duplicates"), { part: "contacts", path: "/contacts", duplicates: true });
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

test("the account whose folder is open follows from the address", () => {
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

test("the areas of the settings have addresses", () => {
  const settings = (address: string) => {
    const { part, ...place } = readPlace(address);
    assert.equal(part, "settings");
    return place;
  };
  assert.deepEqual(settings("/settings"), { path: "/settings" });
  assert.deepEqual(settings("/settings/"), { path: "/settings" });
  for (const { id } of areas) {
    assert.deepEqual(settings(`/settings/${id}`), { path: `/settings/${id}`, area: id });
  }
  const open = { path: "/settings/accounts", area: "accounts" };
  assert.deepEqual(settings("/settings/accounts/new"), { ...open, account: "new" });
  assert.deepEqual(settings("/settings/accounts/3"), { ...open, account: 3 });
  assert.deepEqual(settings("/settings/accounts/3/senders"), { ...open, account: 3, detail: "senders" });
  assert.deepEqual(settings("/settings/accounts/3/rules"), { ...open, account: 3, detail: "rules" });
  assert.deepEqual(settings("/settings/accounts/x"), { ...open, account: 0 }); // there is none
  const users = { path: "/settings/users", area: "users" };
  assert.deepEqual(settings("/settings/users/new"), { ...users, user: "new" });
  assert.deepEqual(settings("/settings/users/3"), { ...users, user: 3 });
  assert.deepEqual(settings("/settings/users/x"), { ...users, user: 0 }); // there is none
  assert.deepEqual(settings("/settings/users/3/senders"), users);
  // What does not exist, or what the user does not see, is the start of the settings.
  for (const address of ["/settings/nothing", "/settings/accounts/3/nothing", "/settings/constructor"]) {
    assert.deepEqual(settings(address), { path: "/settings" });
  }
  assert.deepEqual(readPlace("/settings/app", areas.filter((a) => a.id !== "app")), { part: "settings", path: "/settings" });
});

test("an area can be for some users only", () => {
  const user = { id: 1, name: "ada", admin: false };
  const all: Area[] = [{ id: "app", icon: "device" }, { id: "security", icon: "security", sees: (u) => u.admin }];
  assert.deepEqual(areasOf(user, all).map((a) => a.id), ["app"]);
  assert.deepEqual(areasOf({ ...user, admin: true }, all).map((a) => a.id), ["app", "security"]);
  assert.deepEqual(areasOf({ ...user, admin: true }), areas);
  assert.deepEqual(areasOf(user), areas.filter((a) => a.id !== "users"));
  assert.deepEqual(readPlace("/settings/users/3", areasOf(user)), { part: "settings", path: "/settings" });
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
  const shown = (screen: Screen, part: Part, open?: Open) => {
    const layout = layoutOf(screen, part, open);
    return (Object.keys(layout) as (keyof Layout)[]).filter((k) => layout[k]).join(" ");
  };
  assert.equal(shown("wide", "mail"), "rail column both beside");
  assert.equal(shown("wide", "mail", "message"), "rail column both beside");
  assert.equal(shown("large", "mail"), "rail drawer both beside");
  assert.equal(shown("medium", "mail"), "rail drawer both");
  assert.equal(shown("phone", "mail"), "drawer bottom");
  assert.equal(shown("phone", "mail", "message"), "drawer"); // a message needs the bottom for itself
  // The areas of the settings keep their column on every computer. A phone has one page for them, and one for each.
  assert.equal(shown("wide", "settings"), "rail column both beside");
  assert.equal(shown("medium", "settings"), "rail column both");
  assert.equal(shown("medium", "settings", "area"), "rail column both");
  assert.equal(shown("phone", "settings"), "drawer bottom");
  assert.equal(shown("phone", "settings", "area"), "drawer");
  // The calendar: an event is next to it, takes its place, or fills the screen.
  assert.equal(shown("wide", "calendar", "event"), "rail column both beside");
  assert.equal(shown("large", "calendar", "event"), "rail drawer both beside");
  assert.equal(shown("medium", "calendar", "form"), "rail drawer both");
  assert.equal(shown("phone", "calendar"), "drawer bottom");
  assert.equal(shown("phone", "calendar", "event"), "drawer");
  assert.equal(shown("phone", "calendar", "form"), "drawer");
  // The contacts do the same.
  assert.equal(shown("wide", "contacts", "contact"), "rail column both beside");
  assert.equal(shown("large", "contacts", "contact"), "rail drawer both beside");
  assert.equal(shown("medium", "contacts", "contact"), "rail drawer both");
  assert.equal(shown("phone", "contacts"), "drawer bottom");
  assert.equal(shown("phone", "contacts", "contact"), "drawer");
  assert.equal(shown("phone", "contacts", "form"), "drawer");
  assert.equal(shown("widest", "contacts", "contact"), "rail column both beside");
  // Today's events are only next to an open message, or one that is being written.
  assert.equal(shown("widest", "mail", "message"), "rail column both beside today");
  assert.equal(shown("widest", "mail"), "rail column both beside");
  assert.equal(shown("widest", "mail", "form"), "rail column both beside today");
  // The form for writing fills a phone.
  assert.equal(shown("phone", "mail", "form"), "drawer");
  assert.equal(shown("medium", "mail", "form"), "rail drawer both");
  assert.equal(shown("widest", "calendar", "event"), "rail column both beside");
});

test("the list and what is next to it have enough room", () => {
  // The folders and today's events, as wide as they are in the frame.
  const rail = 4, column = 17, today = 17.5;
  for (const [screen, window] of Object.entries(breakpoints) as [Screen, number][]) {
    const layout = layoutOf(screen, "mail", "message");
    const room = window - rail - (layout.column ? column : 0) - (layout.today ? today : 0);
    const { most } = listWidth(screen, room, 1000);
    assert.ok(most >= leastList && room - most >= besideList(screen), screen);
    assert.equal(listWidth(screen, room, 1000).now, most);
    assert.equal(listWidth(screen, room, 1).now, leastList);
    assert.equal(listWidth(screen, room, most - 0.5).now, most - 0.5);
  }
  // Without enough room, the list stays.
  assert.deepEqual(listWidth("medium", 20, 30), { most: 18, now: 18 });
});

test("the breakpoints are those of the style sheet", () => {
  const css = readFileSync(new URL("./index.css", import.meta.url), "utf8");
  assert.match(css, new RegExp(`--breakpoint-wide: ${breakpoints.wide}rem;`));
  // Tailwind's own "md" and "lg"
  assert.deepEqual([breakpoints.medium, breakpoints.large], [48, 64]);
});

test("filters that a page has stored", () => {
  assert.equal(knownFilter({ filter: "unread" }), "unread");
  assert.equal(knownFilter({ filter: "toString" as keyof typeof filterQueries }), undefined);
  assert.equal(knownFilter({}), undefined);
  assert.equal(knownFilter(null), undefined);
});

test("the address of a tag", () => {
  assert.deepEqual(readPlace("/tag/7"), { part: "mail", list: { tag: 7 }, path: "/tag/7", message: undefined });
  assert.equal(readPlace("/tag/7/m/12").message, 12);
  assert.deepEqual(readPlace("/tag/x").list, { view: "inbox", account: 0 });
});
