import assert from "node:assert/strict";
import test from "node:test";
import { direction, settled } from "./swiping.ts";

test("a finger scrolls or moves the row aside", () => {
  assert.deepEqual([direction(5, 5), direction(12, 3), direction(-12, 3), direction(3, 12), direction(9, -9)], [undefined, "aside", "aside", "scroll", "scroll"]);
});

test("the row stays open from half of its actions on, and does the outermost one from far on", () => {
  const on = (x: number, actions = { start: 2, end: 2 }) => {
    const to = settled(x, 390, actions);
    return to && `${to.side} ${to.at}`;
  };
  assert.deepEqual([on(0), on(79), on(80), on(230), on(240)], [undefined, undefined, "start open", "start open", "start far"]);
  assert.deepEqual([on(-79), on(-80), on(-230), on(-240)], [undefined, "end open", "end open", "end far"]);
  assert.equal(on(300, { start: 0, end: 2 }), undefined);
  // With many actions in a narrow row, they all show before it is far.
  assert.equal(on(-240, { start: 0, end: 3 }), "end open");
});
