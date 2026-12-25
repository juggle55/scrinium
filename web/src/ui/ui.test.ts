import test from "node:test";
import assert from "node:assert/strict";
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { step } from "./focus.ts";
import { icons } from "./icons.ts";

test("the icons are those of the designs", () => {
  const { icons: designed } = JSON.parse(readFileSync(new URL("../../../docs/ui/icons.json", import.meta.url), "utf8")) as { icons: Record<string, string> };
  assert.deepEqual(Object.fromEntries(Object.entries(icons).filter(([name]) => name in designed)), designed);
});

test("arrow keys lead from one button to the next, and around", () => {
  assert.equal(step("ArrowDown", 0, 3), 1);
  assert.equal(step("ArrowRight", 2, 3), 0);
  assert.equal(step("ArrowUp", 0, 3), 2);
  assert.equal(step("ArrowLeft", -1, 3), 2); // nothing has the focus
  assert.equal(step("ArrowDown", -1, 3), 0);
  assert.equal(step("Home", 2, 3), 0);
  assert.equal(step("End", 0, 3), 2);
  assert.equal(step("e", 0, 3), undefined);
  assert.equal(step("ArrowDown", -1, 0), undefined);
});

test("a release has no page with the building blocks", () => {
  const main = readFileSync(new URL("../main.tsx", import.meta.url), "utf8");
  assert.match(main, /if \(import\.meta\.env\.DEV && [^)]*\) \{\s*void import\("\.\/dev\/Blocks"\)/);
  // Nothing else may lead there, or it would be in the bundle.
  const src = new URL("../", import.meta.url);
  const others = readdirSync(src, { recursive: true }).filter((name) => /\.tsx?$/.test(name) && !/^dev[/\\]|^main\.tsx$|\.test\.ts$/.test(name));
  assert.deepEqual(others.filter((name) => /from "[./]*\/dev\//.test(readFileSync(new URL(name, src), "utf8"))), []);
  // Where a release was built, as in CI, look into it as well.
  const assets = new URL("../../dist/assets/", import.meta.url);
  if (existsSync(assets)) {
    for (const name of readdirSync(assets).filter((name) => name.endsWith(".js"))) {
      assert.ok(!readFileSync(new URL(name, assets), "utf8").includes("/dev/ui"), name);
    }
  }
});
