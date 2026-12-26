import assert from "node:assert/strict";
import test from "node:test";
import type { Mailbox, Role } from "./apiTypes.ts";
import { leafName, parentOf, possibleParents } from "./folders.ts";

const box = (id: number, name: string, role: Role = "", delimiter = ".") => ({ id, accountId: 1, name, delimiter, role, unread: 0 }) as Mailbox;

const inbox = box(1, "INBOX", "inbox");
const work = box(2, "INBOX.Work");
const old = box(3, "INBOX.Work.Old");
const workshop = box(4, "INBOX.Workshop");
const lost = box(5, "INBOX.Name.Lost"); // the server has no folder "Name"
const trash = box(6, "INBOX.Trash", "trash");
const archive = box(7, "INBOX.Archive", "archive");
const all = [inbox, work, old, workshop, lost, trash, archive];

test("what a folder is inside of", () => {
  assert.deepEqual(all.slice(1, 5).map((b) => parentOf(b, all)), [0, 2, 0, undefined]);
  assert.deepEqual(all.slice(1, 5).map(leafName), ["Work", "Old", "Workshop", "Lost"]);
  assert.equal(parentOf(box(8, "a.b", "", ""), all), 0); // a server without folders in folders
});

test("where a folder can go", () => {
  const ids = (folder?: Mailbox, list = all) => possibleParents(list, folder).map((f) => f.mailbox.id).sort();
  assert.deepEqual(ids(), [2, 3, 4, 5, 7]);
  assert.deepEqual(ids(work), [4, 5, 7]);
  assert.deepEqual(ids(old), [2, 4, 5, 7]);
  assert.deepEqual(ids(box(9, "INBOX.Trash.Old")), [2, 3, 4, 5, 6, 7]); // it can stay
  assert.deepEqual(ids(undefined, [box(8, "a", "", "")]), []);
});
