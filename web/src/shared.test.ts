import assert from "node:assert/strict";
import test from "node:test";
import type { Account, Mailbox, ReceivedShare, Role } from "./apiTypes.ts";
import { byOwner, firstFolder, foldersOf, mailShares, originOf, sameAccount, shareOf, shareOfFolder, unreadOfShares } from "./shared.ts";

const share = (id: number, change: Partial<ReceivedShare>) =>
  ({ id, kind: change.mailboxId ? "mailbox" : "account", owner: "anna", name: "x", permission: "read", hidden: false, inInbox: false, notify: false, color: "#123", hasInbox: true, ...change }) as ReceivedShare;
const box = (id: number, accountId: number, role: Role = "", change: Partial<Mailbox> = {}) => ({ id, accountId, name: String(id), delimiter: "/", role, unread: 1, shared: true, ...change }) as Mailbox;

const mailboxes = [box(1, 1, "inbox", { shared: false }), box(41, 4, "sent"), box(42, 4, "inbox"), box(51, 5)];

test("each share of mail has one button", () => {
  const all = [share(1, { accountId: 4 }), share(2, { accountId: 4, mailboxId: 42 }), share(3, { accountId: 5, mailboxId: 51 }), share(4, { kind: "calendar" }), share(5, { accountId: 6, hidden: true })];
  const shares = mailShares(all);
  assert.deepEqual(shares.map((s) => s.id), [1, 3]);
  assert.deepEqual(mailShares(all.map((s) => ({ ...s, hidden: s.id === 1 }))).map((s) => s.id), [2, 3, 5]); // the folder is there by itself
  assert.deepEqual(mailShares(undefined), []);
  assert.deepEqual(foldersOf(shares[0], mailboxes).map((m) => m.id), [41, 42]);
  assert.equal(firstFolder(shares[0], mailboxes)?.id, 42);
  assert.equal(firstFolder(shares[1], mailboxes)?.id, 51);
  assert.equal(firstFolder(shares[0], undefined), undefined);
  assert.equal(shareOfFolder(41, mailboxes, shares)?.id, 1);
  assert.equal(shareOfFolder(1, mailboxes, shares), undefined);
  assert.equal(shareOf({ accountId: 5, mailboxId: 52 }, shares), undefined); // only one folder is shared
});

test("whose mail it is", () => {
  const accounts = [{ id: 1, name: "Work", color: "#fff", icon: "work" } as Account];
  const shares = mailShares([share(1, { accountId: 4 })]);
  assert.deepEqual(originOf({ accountId: 1, mailboxId: 1 }, accounts, shares), { name: "Work", color: "#fff", icon: "work", picture: undefined });
  assert.equal(originOf({ accountId: 4, mailboxId: 41 }, accounts, shares)?.name, "anna");
  // Its picture has another address after each change.
  assert.equal(originOf({ accountId: 1, mailboxId: 1 }, [{ ...accounts[0], picture: "ab12" }], shares)?.picture, "/api/v1/accounts/1/picture#ab12");
  assert.equal(originOf({ accountId: 4, mailboxId: 41 }, accounts, mailShares([share(1, { accountId: 4, picture: "cd34" })]))?.picture, "/api/v1/accounts/4/picture#cd34");
  assert.equal(originOf({ accountId: 9, mailboxId: 9 }, accounts, shares), undefined);
});

test("the number on the icon has shared inboxes only if they notify", () => {
  const count = (change: Partial<ReceivedShare>) => unreadOfShares(mailShares([share(1, { accountId: 4, ...change })]), mailboxes);
  assert.equal(count({}), 0);
  assert.equal(count({ notify: true }), 1);
  assert.equal(count({ notify: true, hidden: true }), 0);
  assert.equal(count({ notify: true, state: "paused" }), 0);
  assert.equal(count({ notify: true, mailboxId: 41 }), 0); // that is no inbox
});

test("calendars by whose they are", () => {
  const of = (id: number, name?: string, accountId = 7) => ({ id, accountId: name ? null : accountId, ...(name && { owner: { name, shareId: id * 10 } }) });
  const all = [of(1), of(2), of(3, "anna"), of(4, "tom"), of(5, "anna"), of(6, undefined, 8)];
  assert.deepEqual(byOwner(all).map((g) => [g.owner.name, g.items.map((x) => x.id)]), [["anna", [3, 5]], ["tom", [4]]]);
  assert.deepEqual(sameAccount(all, 1).map((x) => x.id), [1, 2]);
  assert.deepEqual(sameAccount(all, 5).map((x) => x.id), [3, 5]);
});
