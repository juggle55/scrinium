import test from "node:test";
import assert from "node:assert/strict";
import { swiped } from "./swipe.ts";

const swipe = (x1: number, y1: number, x2: number, y2: number) => swiped({ x: x1, y: y1 }, { x: x2, y: y2 }, 390);

test("sideways leads to the next and the previous period", () => {
  assert.equal(swipe(300, 400, 120, 410), 1);
  assert.equal(swipe(120, 400, 300, 380), -1);
});

test("a tap, scrolling and a short or slanted way lead nowhere", () => {
  assert.equal(swipe(200, 400, 200, 400), 0);
  assert.equal(swipe(200, 400, 150, 400), 0);
  assert.equal(swipe(200, 600, 190, 200), 0);
  assert.equal(swipe(300, 400, 200, 460), 0);
});

test("the edges belong to the phone", () => {
  assert.equal(swipe(10, 400, 200, 400), 0);
  assert.equal(swipe(380, 400, 200, 400), 0);
  assert.equal(swipe(40, 400, 200, 400), -1);
});
