import assert from "node:assert/strict";
import test from "node:test";
import { presets } from "../presets.ts";
import { contrast, parse } from "../themes/color.ts";
import { drawingFile, providerDrawings } from "./providers.ts";

test("every provider has a drawing of our own, which can be told from the others", () => {
  assert.deepEqual(Object.keys(providerDrawings).sort(), presets.map((p) => p.name).filter(Boolean).sort());
  const all = Object.values(providerDrawings);
  assert.equal(new Set(all.map((d) => d.path)).size, all.length);
  assert.equal(new Set(all.map((d) => d.ground)).size, all.length);
  for (const [name, { ground, ink }] of Object.entries(providerDrawings)) {
    assert.ok(parse(ground) && contrast(ground, ink) >= 4.5, `${name}: ${contrast(ground, ink).toFixed(2)}`);
  }
});

test("a drawing is a file without anything else in it", () => {
  for (const drawing of Object.values(providerDrawings)) {
    assert.match(drawingFile(drawing), /^<svg xmlns="[^"]+" viewBox="0 0 40 40">(<path [^<>]+\/>){2}<\/svg>$/);
  }
});
