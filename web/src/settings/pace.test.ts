import assert from "node:assert/strict";
import test from "node:test";
import { allowedPaces, inForce } from "./pace.ts";

test("only what the administrator allows can be chosen", () => {
  assert.deepEqual(allowedPaces(1), [1, 2, 5, 15, 30, 60]);
  assert.deepEqual(allowedPaces(15), [15, 30, 60]);
  assert.deepEqual(allowedPaces(60), [60]);
});

test("what was chosen before shows as what counts now", () => {
  assert.deepEqual([0, 1, 5, 30].map((n) => inForce(n, 5)), [0, 5, 5, 30]);
});
