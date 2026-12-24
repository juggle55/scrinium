import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { format, misfit, parse, type Args } from "./message.ts";

type Case = { name: string; language: string; message: string; args?: Args; result?: string; error?: boolean };

test("the same cases as on the server", () => {
  for (const c of JSON.parse(readFileSync("locales/testdata.json", "utf8")) as Case[]) {
    const run = () => format(parse(c.message), c.language, c.args ?? {});
    if (c.error) {
      assert.throws(run, c.name);
    } else {
      assert.equal(run(), c.result, c.name);
    }
  }
});

test("what cannot take the place of an English text", () => {
  const compare = (english: string, translated: string) => misfit(parse(english), parse(translated));
  assert.equal(compare("{a} {b}", "{b}"), "");
  assert.equal(compare("{n, plural, other {#}}", "{n}"), "");
  assert.match(compare("{name}", "{nome}"), /nome.*not in the English/);
  assert.match(compare("{n}", "{n, plural, other {#}}"), /no number/);
});
