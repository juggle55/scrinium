import assert from "node:assert/strict";
import test from "node:test";
import { defaultSender, forNewCollections, isReadOnly, obstacle, possibleSenders, withDAV, withMail } from "./accounts.ts";
import type { Account, Mailbox, Sender } from "./apiTypes.ts";

const account = (id: number, change: Partial<Account> = {}) =>
  ({ id, enabled: true, readOnly: false, mail: { senders: [{ id: id * 10, address: `${id}@x.test` }, { id: id * 10 + 1, address: `more${id}@x.test` }] }, dav: null, ...change }) as Account;
const ids = (list: Sender[]) => list.map((s) => s.id);

test("nothing is sent from a read-only account", () => {
  const all = [account(1, { readOnly: true }), account(2, { enabled: false }), account(3)];
  assert.deepEqual(ids(possibleSenders(all, 0)), [30, 31]);
  assert.deepEqual(ids(possibleSenders(all, 10)), [30, 31]); // not even if a draft has it
  assert.deepEqual(ids(possibleSenders(all, 20)), [20, 30, 31]); // unlike a paused one
  assert.equal(defaultSender(all), 3);
  assert.equal(defaultSender(all.slice(0, 2)), 2);
  assert.equal(defaultSender(all.slice(0, 1)), undefined);
  assert.equal(defaultSender(undefined), undefined);
});

test("what cannot be done with messages", () => {
  const accounts = [account(1, { readOnly: true }), account(2)];
  const unread = { accountId: 1, seen: false };
  const here = { accountId: 1, seen: true };
  const elsewhere = { accountId: 1, seen: true, seenOnServer: true };
  const other = { accountId: 2, seen: true, seenOnServer: true };
  assert.equal(isReadOnly(here, accounts), true);
  assert.equal(isReadOnly(other, accounts), false);
  assert.equal(isReadOnly(here, undefined), false); // while the accounts are loading, the server decides
  assert.equal(obstacle([], accounts), undefined);
  assert.equal(obstacle([unread, here], accounts), "readOnly");
  assert.equal(obstacle([unread, other], accounts), undefined); // the server says what stays
  assert.equal(obstacle([unread], accounts, true), undefined);
  assert.equal(obstacle([here, elsewhere], accounts, true), undefined);
  assert.equal(obstacle([elsewhere], accounts, true), "readElsewhere");
  assert.equal(obstacle([elsewhere, other], accounts, true), undefined);
});

test("what cannot be done with messages that others share", () => {
  const mailboxes = [{ id: 41, onlyRead: true }, { id: 51 }] as Mailbox[];
  const toRead = { accountId: 4, mailboxId: 41, seen: true, seenOnServer: true };
  const toWrite = { accountId: 5, mailboxId: 51, seen: true, seenOnServer: true };
  assert.equal(obstacle([toRead], [account(1)], false, mailboxes), "sharedToRead");
  assert.equal(obstacle([toRead], [account(1)], true, mailboxes), "readElsewhere");
  assert.equal(obstacle([{ ...toRead, seen: false }], [account(1)], true, mailboxes), undefined);
  assert.equal(obstacle([toWrite], [account(1)], false, mailboxes), undefined);
  assert.equal(obstacle([toRead, toWrite], [account(1)], false, mailboxes), undefined);
});

test("what each part of the pages gets to see", () => {
  const dav = { mail: null, dav: { username: "robin" } } as Partial<Account>;
  const all = [account(1), account(2, dav), account(3, { ...dav, enabled: false }), account(4, { ...dav, readOnly: true })];
  assert.deepEqual(withMail(all).map((a) => a.id), [1]);
  assert.deepEqual(withDAV(all).map((a) => a.id), [2, 3, 4]);
  assert.deepEqual(forNewCollections(withDAV(all)).map((a) => a.id), [2]);
  assert.deepEqual(ids(possibleSenders(all, 0)), [10, 11]); // calendars send nothing
});
