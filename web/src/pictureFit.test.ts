import assert from "node:assert/strict";
import test from "node:test";
import { fitOf } from "./pictureFit.ts";

type Pixel = [number, number, number, number];
const clear: Pixel = [0, 0, 0, 0];
const red: Pixel = [200, 30, 30, 255];
const white: Pixel = [255, 255, 255, 255];
const draw = (width: number, height: number, at: (x: number, y: number) => Pixel) =>
  Array.from({ length: width * height }, (_, i) => at(i % width, Math.floor(i / width))).flat();
const near = (got: number, want: number) => assert.ok(Math.abs(got - want) < 1, `${got}, not ${want}`);

test("a square logo gets smaller, so that its corners are in the circle", () => {
  const fit = fitOf(draw(100, 100, (x, y) => (x >= 10 && x < 50 && y >= 20 && y < 60 ? red : clear)), 100, 100)!;
  assert.deepEqual([fit.x, fit.y, fit.ground], [30, 40, undefined]);
  near(fit.radius, Math.hypot(20, 20) * 1.08);
});

test("a round one fills the button", () => {
  const fit = fitOf(draw(100, 100, (x, y) => (Math.hypot(x + 0.5 - 50, y + 0.5 - 50) <= 40 ? red : clear)), 100, 100)!;
  assert.deepEqual([fit.x, fit.y], [50, 50]);
  near(fit.radius, 40);
});

test("a wide one stays whole", () => {
  const fit = fitOf(draw(200, 50, () => [200, 30, 30, 200]), 200, 50)!;
  assert.deepEqual([fit.x, fit.y], [100, 25]);
  assert.ok(fit.radius > 100);
});

test("a ground of its own goes on around it, also with the noise of a JPEG", () => {
  const noisy = (x: number, y: number): Pixel => (x >= 40 && x < 60 && y >= 40 && y < 60 ? red : [250 + ((x + y) % 5), 252, 251, 255]);
  const fit = fitOf(draw(100, 100, noisy), 100, 100)!;
  assert.deepEqual([fit.x, fit.y, fit.ground], [50, 50, "#fafcfb"]);
  near(fit.radius, Math.hypot(10, 10) * 1.08);
});

test("a photo fills the button with its middle", () => {
  assert.deepEqual(fitOf(draw(80, 60, (x, y) => [x * 3, y * 4, 90, 255]), 80, 60), { x: 40, y: 30, radius: 30 });
});

test("one colour is a picture, and nothing is none", () => {
  assert.deepEqual(fitOf(draw(10, 10, () => white), 10, 10), { x: 5, y: 5, radius: 5, ground: "#ffffff" });
  assert.equal(fitOf(draw(10, 10, () => clear), 10, 10), undefined);
});
