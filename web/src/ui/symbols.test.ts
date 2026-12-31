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

test("the icons for providers belong to those that Scrinium knows", () => {
  // Not every provider has one: a new icon needs a migration.
  const names = presets.map((p) => p.name.split(/ |\.com/)[0].toLowerCase().replace(/[^a-z]/g, ""));
  const drawn = ["gmail", "outlook", "posteo", "mailboxorg", "fastmail", "gmx", "webde"];
  assert.deepEqual(drawn.filter((name) => !Object.hasOwn(symbols, name) || !names.includes(name)), []);
});
