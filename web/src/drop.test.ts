import assert from "node:assert/strict";
import test from "node:test";
import type { Account, AddressBook, ContactGroup, Mailbox, Role, Tag, View } from "./apiTypes.ts";
import { outcomeOf, type DraggedMessage, type DropTarget, type Reason, type World } from "./drop.ts";

const box = (id: number, accountId: number, role: Role = "", change: Partial<Mailbox> = {}) => ({ id, accountId, name: String(id), delimiter: "/", role, unread: 0, ...change }) as Mailbox;
const book = (id: number, accountId: number | null, change: Partial<AddressBook> = {}) => ({ id, accountId, name: String(id), readOnly: false, hidden: false, ...change }) as AddressBook;
const owner = (name: string) => ({ name }) as AddressBook["owner"];

// Accounts 1 and 2 are one's own, 3 is read-only, 4 is shared to write, 5 to read, and of 6 there is a single folder.
const world: World = {
  accounts: [{ id: 1 }, { id: 2 }, { id: 3, readOnly: true }] as Account[],
  mailboxes: [
    box(10, 1, "inbox"), box(11, 1), box(12, 1, "trash"), box(13, 1, "junk"), box(14, 1, "archive"), box(15, 1, "drafts"), box(16, 1, "sent"), box(17, 1, "later"),
    box(20, 2, "inbox"), box(21, 2),
    box(30, 3, "inbox"), box(31, 3),
    ...[box(40, 4, "inbox"), box(41, 4), box(42, 4, "later"), box(43, 4, "trash"), box(60, 6)].map((b) => ({ ...b, shared: true })),
    ...[box(50, 5, "inbox"), box(51, 5)].map((b) => ({ ...b, shared: true, onlyRead: true })),
  ],
  addressBooks: [book(1, 1), book(2, 1), book(3, 1, { readOnly: true }), book(4, 2), book(5, null, { owner: owner("anna") }), book(6, null, { owner: owner("anna") }), book(7, null, { owner: owner("ben") }), book(8, null, { owner: owner("anna"), readOnly: true })],
};

let last = 0;
const mail = (mailboxId: number, change: Partial<DraggedMessage> = {}): DraggedMessage => ({ id: ++last, mailboxId, accountId: Math.floor(mailboxId / 10), seen: true, seenOnServer: true, flagged: false, ...change });

/** What happens, in short: "move 11", "trash", or why nothing does. With several, how many of them. */
function drop(messages: DraggedMessage[], target: DropTarget): string {
  const out = outcomeOf({ messages }, target, world);
  switch (out.does) {
    case "nothing":
      return `no: ${out.because}`;
    case "move":
      return out.moves.map((m) => `move ${m.mailboxId} ×${m.messages.length}`).join(", ");
    case "changeBook":
    case "addMember":
      throw new Error(out.does);
    default:
      return `${out.does} ×${out.messages.length}`;
  }
}
const no = (because: Reason) => `no: ${because}`;
const views: View[] = ["inbox", "starred", "drafts", "sent", "archive"];

test("one message", () => {
  const into = (mailbox: number, from = 10) => drop([mail(from)], { mailbox });
  assert.equal(into(11), "move 11 ×1");
  assert.equal(into(10), no("there"));
  assert.equal(into(12), "trash ×1");
  assert.equal(into(13), "junk ×1");
  assert.equal(into(14), "move 14 ×1");
  assert.equal(into(15), "move 15 ×1"); // as in the dialog
  assert.equal(into(16), "move 16 ×1");
  assert.equal(into(17), "putAway ×1");
  assert.equal(into(17, 13), no("never")); // junk cannot be put away
  assert.equal(into(10, 13), "move 10 ×1");
  assert.equal(into(21), no("otherAccount"));
  assert.equal(into(31), no("otherAccount"));
  assert.equal(into(99), no("noFolder")); // the browser gets no folders that cannot hold messages
  assert.deepEqual(views.map((view) => drop([mail(11)], { view })), ["move 10 ×1", "flag ×1", no("never"), no("never"), "archive ×1"]);
  assert.equal(drop([mail(10)], { view: "inbox" }), no("there"));
  assert.equal(drop([mail(14)], { view: "archive" }), no("there"));
  assert.equal(drop([mail(10, { flagged: true })], { view: "starred" }), no("there"));
  assert.equal(drop([mail(10)], { later: true }), "putAway ×1");
  assert.equal(drop([mail(17)], { later: true }), no("there"));
  assert.equal(drop([mail(17)], { mailbox: 17 }), no("there"));
  assert.equal(drop([mail(10)], { addressBook: 1 }), no("never"));
  assert.equal(drop([], { mailbox: 11 }), no("never"));
});

test("a selection or a conversation of one account", () => {
  const some = [mail(10), mail(10, { flagged: true }), mail(11)];
  assert.equal(drop(some, { mailbox: 14 }), "move 14 ×3");
  // What is there already stays as it is.
  assert.equal(drop(some, { mailbox: 11 }), "move 11 ×2");
  assert.equal(drop([...some, mail(12)], { mailbox: 12 }), "trash ×3");
  assert.equal(drop(some, { view: "inbox" }), "move 10 ×1");
  assert.equal(drop(some, { view: "starred" }), "flag ×2");
  assert.equal(drop([...some, mail(14)], { view: "archive" }), "archive ×3");
  assert.equal(drop(some, { later: true }), "putAway ×3");
  assert.equal(drop([...some, mail(12)], { later: true }), no("never"));
});

test("a selection from several accounts", () => {
  const some = [mail(11), mail(21), mail(11), mail(41)];
  for (const mailbox of [10, 12, 13, 14, 17, 20, 40]) {
    assert.equal(drop(some, { mailbox }), no("severalAccounts"), `${mailbox}`);
  }
  assert.deepEqual(views.map((view) => drop(some, { view })), ["move 10 ×2, move 20 ×1, move 40 ×1", "flag ×4", no("never"), no("never"), "archive ×4"]);
  assert.equal(drop([mail(10), mail(21)], { view: "inbox" }), "move 20 ×1");
  assert.equal(drop([mail(10), mail(20)], { later: true }), "putAway ×2");
  assert.equal(drop(some, { later: true }), no("never")); // only one's own
});

test("read-only accounts, and what others share", () => {
  const targets: DropTarget[] = [{ mailbox: 30 }, { mailbox: 50 }, { mailbox: 11 }, { later: true }, ...views.map((view) => ({ view }))];
  for (const from of [31, 51]) {
    assert.deepEqual(targets.map((t) => drop([mail(from)], t)), targets.map(() => no("readOnly")), `${from}`);
  }
  assert.equal(drop([mail(40)], { mailbox: 41 }), "move 41 ×1");
  assert.equal(drop([mail(40)], { mailbox: 43 }), "trash ×1");
  assert.equal(drop([mail(40)], { mailbox: 42 }), no("never"));
  assert.equal(drop([mail(40)], { mailbox: 11 }), no("otherAccount"));
  assert.equal(drop([mail(10)], { mailbox: 41 }), no("otherAccount"));
  assert.equal(drop([mail(41)], { view: "inbox" }), "move 40 ×1");
  assert.equal(drop([mail(60)], { view: "inbox" }), no("noFolder"));
  // Some of them can change: the server says what happened to the others, as after the buttons.
  assert.equal(drop([mail(11), mail(31)], { view: "archive" }), "archive ×2");
  const half = { ...world, mailboxes: [box(70, 7, "", { shared: true }), box(71, 7, "", { shared: true, onlyRead: true })] };
  assert.deepEqual(outcomeOf({ messages: [mail(70)] }, { mailbox: 71 }, half), { does: "nothing", because: "readOnly" });
});

test("contacts", () => {
  const group = (id: number, addressBookId: number, members: number[] = []) => ({ id, addressBookId, name: "Family", members, addresses: [], unknown: 0 }) as ContactGroup;
  const into = (from: number, target: DropTarget) => {
    const out = outcomeOf({ contact: { id: 7, addressBookId: from, name: "Ada" } }, target, world);
    return out.does === "nothing" ? no(out.because) : out.does;
  };
  assert.equal(into(1, { addressBook: 2 }), "changeBook");
  assert.equal(into(1, { addressBook: 1 }), no("there"));
  assert.equal(into(1, { addressBook: 3 }), no("readOnly"));
  assert.equal(into(3, { addressBook: 1 }), no("readOnly"));
  assert.equal(into(1, { addressBook: 4 }), no("otherAccount"));
  assert.equal(into(1, { addressBook: 5 }), no("otherAccount"));
  assert.equal(into(5, { addressBook: 6 }), "changeBook");
  assert.equal(into(5, { addressBook: 7 }), no("otherAccount"));
  assert.equal(into(5, { addressBook: 8 }), no("readOnly"));
  assert.equal(into(1, { addressBook: 99 }), no("noFolder"));

  assert.equal(into(1, { group: group(1, 2) }), "addMember");
  assert.equal(into(1, { group: group(1, 2, [7]) }), no("there"));
  assert.equal(into(1, { group: group(1, 4) }), no("otherAccount"));
  assert.equal(into(1, { group: group(1, 3) }), no("readOnly"));
  // One that is only a name in its contacts.
  assert.equal(into(4, { group: group(0, 0) }), "addMember");
  assert.equal(into(3, { group: group(0, 0) }), no("readOnly"));

  for (const target of [{ mailbox: 11 }, { view: "inbox" }, { later: true }] satisfies DropTarget[]) {
    assert.equal(into(1, target), no("never"));
  }
});

test("a tag takes messages of all accounts that do not have it yet", () => {
  const tag: Tag = { id: 1, name: "Tax", color: "#000000", keyword: "tax" };
  assert.equal(drop([mail(10), mail(21), mail(40)], { tag }), "tag ×3");
  assert.equal(drop([mail(10, { keywords: ["tax"] }), mail(11, { keywords: ["other"] })], { tag }), "tag ×1");
  assert.equal(drop([mail(10, { keywords: ["other", "tax"] })], { tag }), no("there"));
  assert.equal(drop([mail(31)], { tag }), no("readOnly"));
  assert.equal(drop([mail(50)], { tag }), no("readOnly"));
});
