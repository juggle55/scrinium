import assert from "node:assert/strict";
import test from "node:test";
import { closes, direction, settled } from "./swiping.ts";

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

test("a drawer closes after a third of the way, or a short and fast one", () => {
  const on = (x: number, speed = 0) => closes(x, 300, speed);
  assert.deepEqual([on(-90), on(-110), on(-300)], [false, true, true]);
  assert.deepEqual([on(-40, -0.8), on(-40, -0.2), on(-5, -2)], [true, false, false]);
  // Whoever takes it back quickly wants to keep it.
  assert.deepEqual([on(-110, 0.8), on(-110, 0.1), on(40, 1)], [false, true, false]);
});
