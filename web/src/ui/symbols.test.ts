import assert from "node:assert/strict";
import test from "node:test";
import { presets } from "../presets.ts";
import { icons } from "./icons.ts";
import { symbols } from "./symbols.ts";

test("every icon of an account can be told from the others", () => {
  // They all have the colour of the account.
  const drawn = Object.values(symbols).map((name) => icons[name]);
  assert.equal(new Set(drawn).size, drawn.length);
});

test("every provider that Scrinium knows has one", () => {
  // iCloud has none: a new icon needs a migration.
  const names = presets.filter((p) => p.name !== "iCloud").map((p) => p.name.split(/ |\.com/)[0].toLowerCase().replace(/[^a-z]/g, "")).filter(Boolean);
  assert.equal(names.length, 7);
  assert.deepEqual(names.filter((name) => !Object.hasOwn(symbols, name)), []);
});
