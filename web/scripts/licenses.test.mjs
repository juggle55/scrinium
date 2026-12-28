import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { fromNpm } from "./licenses.mjs";

const read = (path) => readFileSync(new URL(path, import.meta.url), "utf8");
const { own, parts } = JSON.parse(read("../src/licenses.json"));

test("the list of licences has everything from npm that the browser gets", () => {
  for (const { name, version } of fromNpm()) {
    assert.equal(parts.find((p) => p.name === name)?.version, version, `${name}: run make licenses`);
  }
});

test("the texts of all licences are there", () => {
  const all = read("../public/licenses.txt");
  assert.ok(all.includes(own));
  for (const { name, version, licence } of parts) {
    assert.ok(all.includes(`\n${[name, version].filter(Boolean).join(" ")} (${licence})\n`), name);
  }
});
