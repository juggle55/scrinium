import test from "node:test";
import assert from "node:assert/strict";
import type { ImportSource } from "./apiTypes";
import { choiceOf, newTarget, targetFor } from "./importTargets.ts";

const source = (kind: ImportSource["kind"], name: string, entries = 1): ImportSource => ({ kind, name, entries, color: "", problems: 0, others: 0, columns: [] });
const places = [
  { id: 1, accountId: 5, name: "Home", readOnly: false },
  { id: 2, accountId: 5, name: "Work", readOnly: false },
];

test("where the entries of a file go", () => {
  const where = (...args: Parameters<typeof targetFor>) => {
    const target = targetFor(...args);
    return target.collectionId || target.newName;
  };
  assert.equal(where(source("events", "work "), places, [5, 6], undefined, 0, "Import"), 2);
  assert.equal(where(source("events", "Club"), places, [5, 6], undefined, 0, "Import"), "Club");
  assert.equal(where(source("tasks", "work"), places, [5, 6], undefined, 0, "Import"), 2);
  assert.equal(where(source("tasks", "Club"), places, [5, 6], undefined, 0, "Import"), "Club");
  assert.equal(where(source("contacts", "Club"), places, [5, 6], undefined, 0, "Import"), 1);
  assert.equal(where(source("contacts", "Club"), places, [5, 6], "new:5", 0, "Import"), "Club");
  assert.equal(where(source("contacts", ""), [], [5, 6], undefined, 0, "Import"), "Import");
  assert.equal(where(source("events", "Club"), places, [5, 6], 1, 0, "Import"), 1);
  assert.equal(where(source("events", "Club"), places, [5, 6], "none", 0, "Import"), "");
  assert.equal(where(source("events", "Club", 0), places, [5, 6], undefined, 0, "Import"), "");
  // It was created before the import broke off.
  assert.equal(where(source("events", "Work"), places, [5, 6], "new:5", 0, "Import"), 2);
  // It was deleted meanwhile.
  assert.equal(where(source("events", "Club"), places, [5, 6], 9, 0, "Import"), "Club");
  assert.equal(newTarget(source("events", "Work"), places, 5, 0, "Import"), undefined);
  assert.match(newTarget(source("events", "Club"), places, 5, 99, "Import")!.color, /^#[0-9a-f]{6}$/);
});

test("into which account something new goes", () => {
  const go = (...args: Parameters<typeof targetFor>) => targetFor(...args);
  const club = source("events", "Club");
  assert.equal(go(club, places, [5, 6], undefined, 0, "Import").accountId, 5);
  assert.equal(go(club, places, [5, 6], "new:6", 0, "Import").accountId, 6);
  assert.equal(go(club, places, [5], "new:6", 0, "Import").accountId, 5); // it was deleted meanwhile
  assert.equal(choiceOf(go(club, places, [], undefined, 0, "Import")), "none");
  // The same name in another account is something else.
  const work = source("events", "Work");
  assert.equal(choiceOf(go(work, places, [5, 6], "new:6", 0, "Import")), "new:6");
  assert.equal(choiceOf(go(work, places, [5, 6], "new:5", 0, "Import")), 2);
});
