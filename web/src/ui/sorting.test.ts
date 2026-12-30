import assert from "node:assert/strict";
import test from "node:test";
import { moved, placeOf } from "./sorting.ts";

test("an entry goes to another place", () => {
  assert.deepEqual(moved([1, 2, 3], 1, 2), [2, 3, 1]);
  assert.deepEqual(moved([1, 2, 3], 3, 0), [3, 1, 2]);
  assert.deepEqual(moved([1, 2, 3], 2, 1), [1, 2, 3]);
  assert.deepEqual(moved([1, 2, 3], 1, -1), [1, 2, 3]);
  assert.deepEqual(moved([1, 2, 3], 3, 9), [1, 2, 3]);
});

test("the place depends on the middles of the others", () => {
  assert.deepEqual([0, 100, 101, 500].map((y) => placeOf(y, [100, 300])), [0, 0, 1, 2]);
});

test("others that make room do not send it back", () => {
  // The second entry, 100 high, moves up by the 100 of the first one that was dragged below its middle.
  const y = 151;
  assert.equal(placeOf(y, [150]), 1);
  assert.equal(placeOf(y, [50]), 1);
});
