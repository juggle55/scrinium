import assert from "node:assert/strict";
import test from "node:test";
import type { KeyList } from "./apiTypes.ts";
import { inFours, ownKeyFor, withoutKey } from "./encryption.ts";

const own = (id: number, ...addresses: string[]) => ({ id, addresses, fingerprint: "", createdAt: "", expires: "", unlocked: true, public: "" });
const other = (address: string, usable = true) => ({ id: 1, address, usable, fingerprint: "", source: "file" as const, verified: false, addedAt: "" });
const keys: KeyList = { own: [own(2, "robin@example.org"), own(1, "robin@example.org", "work@example.org")], others: [other("anna@example.org"), other("old@example.org", false)] };

test("the newest key of an address", () => {
  assert.equal(ownKeyFor(keys, "Robin@example.org")?.id, 2);
  assert.equal(ownKeyFor(keys, "work@example.org")?.id, 1);
  assert.equal(ownKeyFor(keys, "x@example.org"), undefined);
  assert.equal(ownKeyFor(undefined, "x@example.org"), undefined);
});

test("who has no key", () => {
  assert.deepEqual(withoutKey(keys, "Anna <Anna@example.org>, bob@example.org, old@example.org", "Bob <BOB@example.org>, work@example.org, som"), ["bob@example.org", "old@example.org"]);
  assert.deepEqual(withoutKey(keys, "", ""), []);
});

test("a fingerprint can be compared", () => assert.equal(inFours("ABCDEF0123"), "ABCD EF01 23"));
