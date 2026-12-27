import test from "node:test";
import assert from "node:assert/strict";
import type { ImportSource } from "./apiTypes";
import { newTarget, targetFor } from "./importTargets.ts";

const source = (kind: ImportSource["kind"], name: string, entries = 1): ImportSource => ({ kind, name, entries, color: "", problems: 0, others: 0, columns: [] });
const places = [
  { id: 1, name: "Home", readOnly: false },
  { id: 2, name: "Work", readOnly: false },
];

test("where the entries of a file go", () => {
  const where = (...args: Parameters<typeof targetFor>) => {
    const target = targetFor(...args);
    return target.collectionId || target.newName;
  };
  assert.equal(where(source("events", "work "), places, undefined, 0, "Import"), 2);
  assert.equal(where(source("events", "Club"), places, undefined, 0, "Import"), "Club");
  assert.equal(where(source("tasks", "work"), places, undefined, 0, "Import"), 2);
  assert.equal(where(source("tasks", "Club"), places, undefined, 0, "Import"), "Club");
  assert.equal(where(source("contacts", "Club"), places, undefined, 0, "Import"), 1);
  assert.equal(where(source("contacts", "Club"), places, "new", 0, "Import"), "Club");
  assert.equal(where(source("contacts", ""), [], undefined, 0, "Import"), "Import");
  assert.equal(where(source("events", "Club"), places, 1, 0, "Import"), 1);
  assert.equal(where(source("events", "Club"), places, "none", 0, "Import"), "");
  assert.equal(where(source("events", "Club", 0), places, undefined, 0, "Import"), "");
  // It was created before the import broke off.
  assert.equal(where(source("events", "Work"), places, "new", 0, "Import"), 2);
  // It was deleted meanwhile.
  assert.equal(where(source("events", "Club"), places, 9, 0, "Import"), "Club");
  assert.equal(newTarget(source("events", "Work"), places, 0, "Import"), undefined);
  assert.match(newTarget(source("events", "Club"), places, 99, "Import")!.color, /^#[0-9a-f]{6}$/);
});
