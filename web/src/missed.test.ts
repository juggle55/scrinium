import assert from "node:assert/strict";
import test, { mock } from "node:test";
import { watchForMissed } from "./missed.ts";

function setUp() {
  mock.timers.enable({ apis: ["setTimeout", "Date"] });
  let reloads = 0;
  let silent = 0;
  const watch = watchForMissed({ missed: () => reloads++, silent: () => silent++ });
  return { watch, reloads: () => reloads, silent: () => silent };
}
test.afterEach(() => mock.timers.reset());

test("nothing is loaded again if nothing has happened until the connection is there", () => {
  const { watch, reloads } = setUp();
  watch.answered("a-3");
  watch.answered(null);
  watch.answered("a-3");
  watch.hello("a-3");
  watch.answered("a-3"); // was on its way
  assert.equal(reloads(), 0);
});

test("what happens before the connection is there is loaded again", () => {
  const { watch, reloads } = setUp();
  watch.answered("a-9");
  watch.answered("a-10"); // the first answer does not have it yet
  watch.hello("a-10");
  assert.equal(reloads(), 1);
});

test("so is an answer from before that only comes then", () => {
  const { watch, reloads } = setUp();
  watch.answered("a-4");
  watch.hello("a-4");
  watch.answered("a-3");
  assert.equal(reloads(), 1);
});

test("after a break, only what was missed counts", () => {
  const { watch, reloads } = setUp();
  watch.answered("a-3");
  watch.hello("a-3");
  watch.heard("a-4");
  watch.answered("a-4");
  watch.lost();
  watch.hello("a-4");
  assert.equal(reloads(), 0);
  watch.lost();
  watch.answered("a-6"); // new, but the rest of the page is not
  watch.hello("a-6");
  assert.equal(reloads(), 1);
});

test("a server that was started again counts from the beginning", () => {
  const { watch, reloads } = setUp();
  watch.answered("a-3");
  watch.hello("a-3");
  watch.lost();
  watch.hello("b-3");
  assert.equal(reloads(), 1);
});

test("without any count, it is loaded again to be sure, and nothing of one user counts for the next", () => {
  const { watch, reloads } = setUp();
  watch.hello("a-3");
  assert.equal(reloads(), 1);
  watch.forget();
  watch.answered("a-0");
  watch.hello("a-0");
  assert.equal(reloads(), 1);
});

test("a connection that says nothing any more is noticed with the next answer", () => {
  const { watch, silent } = setUp();
  watch.answered("a-3");
  watch.hello("a-3");
  watch.answered("a-4");
  watch.heard("a-4"); // only a moment later
  mock.timers.tick(5000);
  assert.equal(silent(), 0);
  watch.answered("a-5");
  watch.answered("a-6");
  mock.timers.tick(5000);
  assert.equal(silent(), 1);
});

test("what was loaded counts as long as the page hears of changes, and while it connects for the first time", () => {
  const { watch } = setUp();
  assert.ok(watch.hears());
  mock.timers.tick(20_000);
  assert.equal(watch.hears(), false);
  watch.hello("a-3");
  assert.ok(watch.hears());
  watch.lost();
  assert.equal(watch.hears(), false);
  watch.hello("a-3");
  assert.ok(watch.hears());
});

test("an attempt to connect that fails or is given up does not end the patience for the first connection", () => {
  const { watch, reloads } = setUp();
  watch.answered("a-3");
  watch.lost();
  assert.ok(watch.hears());
  watch.hello("a-3");
  assert.equal(reloads(), 0);
  watch.forget();
  watch.lost();
  mock.timers.tick(10_001);
  assert.equal(watch.hears(), false);
});
