import assert from "node:assert/strict";
import test from "node:test";
import type { AddressBook, Contact, ContactGroup } from "../apiTypes.ts";
import { canChange, groupKey, matchGroups, peopleOf, sortGroups, withMember } from "./groups.ts";

const contact = (id: number, name: string, emails: string[] = [], addressBookId = 1): Contact => ({ id, addressBookId, name, firstName: name, lastName: "", nickname: "", organization: "", emails, phones: [], hasPhoto: false });
const group = (change: Partial<ContactGroup>): ContactGroup => ({ id: 1, addressBookId: 1, name: "Choir", members: [], addresses: [], unknown: 0, ...change });

test("a message reaches one address of each", () => {
  const contacts = [contact(1, "Ada", ["ada@x.example", "ada@home.example"]), contact(2, "Bo"), contact(3, "cy@x.example", ["cy@x.example"]), contact(4, "Ada again", ["ADA@x.example"])];
  assert.deepEqual(peopleOf(group({ members: [3, 1, 2, 4, 99], addresses: ["d@x.example", "cy@X.example"] }), contacts), {
    people: [{ name: "", addr: "cy@x.example" }, { name: "Ada", addr: "ada@x.example" }, { name: "", addr: "d@x.example" }],
    without: ["Bo"],
  });
});

test("groups are found by the beginnings of words", () => {
  const groups = ["Chor St. Ägidien", "Orchester", "Nachbarn (alt)"].map((name, id) => group({ id: id + 1, name, members: [1] }));
  const found = (typed: string) => matchGroups(groups, typed).map((g) => g.id).join();
  assert.equal(found("cho"), "1");
  assert.equal(found("agi ch"), "1");
  assert.equal(found("alt"), "3");
  assert.equal(found("hor"), "");
  assert.equal(found(" "), "");
  assert.equal(matchGroups([group({ members: [] })], "ch").length, 0); // nobody to write to
});

test("who can be put where", () => {
  const book = (id: number, change: Partial<AddressBook> = {}): AddressBook => ({ id, accountId: change.owner ? null : 1, name: "", readOnly: false, serverReadOnly: false, hidden: false, contacts: 0, unreadable: 0, ...change });
  const owner = { name: "anna", shareId: 1 } as AddressBook["owner"];
  const books = [book(1), book(2, { readOnly: true }), book(3, { owner }), book(4)];
  const [mine, readOnly, annas, other] = [1, 2, 3, 4].map((b) => ({ addressBookId: b }));
  assert.deepEqual([mine, readOnly, annas, other].map((c) => canChange(group({}), c, books)), [true, true, false, true]); // the group changes, and not the contact
  assert.deepEqual([mine, annas].map((c) => canChange(group({ addressBookId: 3 }), c, books)), [false, true]);
  assert.equal(canChange(group({ addressBookId: 2 }), mine, books), false);
  assert.deepEqual([mine, readOnly, annas].map((c) => canChange(group({ id: 0, addressBookId: 0 }), c, books)), [true, false, true]); // the contact changes
  assert.equal(canChange(group({}), { addressBookId: 5 }, [...books, book(5, { accountId: 2 })]), false); // another server
});

test("order, keys and members", () => {
  const list = [group({ id: 2, name: "Ähren 10" }), group({ id: 3, name: "Zoo" }), group({ id: 0, name: "Ähren 9" })];
  assert.deepEqual(sortGroups(list, "de").map(groupKey), ["#Ähren 9", "2", "3"]);
  const g = group({ members: [1, 2] });
  assert.deepEqual(withMember(g, 2, true).members, [1, 2]);
  assert.deepEqual(withMember(g, 1, false).members, [2]);
});
