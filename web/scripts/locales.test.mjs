import test from "node:test";
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import ts from "typescript";
import { compare, pseudo } from "./locales.mjs";
import { format, parse } from "../src/i18n/message.ts";

const english = { a: "A", b: { hello: "Hello {name}", n: "{n, plural, one {# a} other {# as}}", c: "{x} times" } };
const change = (b) => compare(english, { a: "A", b: { ...english.b, ...b } });

test("what is wrong with a translation", () => {
  assert.deepEqual(compare(english, english), { wrong: [], missing: [], obsolete: [], total: 4 });
  assert.deepEqual(compare(english, { b: { ...english.b } }).missing, ["a"]);
  assert.deepEqual(change({ old: "x" }).obsolete, ["b.old"]);
  assert.match(change({ hello: "Hallo {nome}" }).wrong[0], /b\.hello: \{nome\} is not in the English text/);
  assert.match(change({ c: "{x, plural, other {# mal}}" }).wrong[0], /b\.c: .*no number/);
  assert.match(change({ hello: "Hallo {name" }).wrong[0], /b\.hello/);
  assert.match(change({ hello: ["Hallo"] }).wrong[0], /b\.hello/);
  assert.deepEqual(change({ n: "{n}" }).wrong, []);
});

test("the pseudo-language can be read like any other", () => {
  const { meta, ...areas } = pseudo(JSON.parse(readFileSync("locales/en.json", "utf8")));
  assert.equal(meta.dir, "ltr");
  assert.equal(format(parse(areas.login.wait), "en", { seconds: 1 }).replace(/~+/, ""), "⟦Too many failed attempts. Try again in 1 seconds.⟧");
  assert.deepEqual(compare(JSON.parse(readFileSync("locales/en.json", "utf8")), { meta, ...areas }).wrong, []);
});

/** Letters outside ASCII in code, without its comments. Those on a line with a comment "letters: why" are allowed. */
function foreignLetters(name, code) {
  const found = [];
  const file = ts.createSourceFile(name, code, ts.ScriptTarget.Latest, true, name.endsWith("x") ? ts.ScriptKind.TSX : ts.ScriptKind.TS);
  const lines = code.split("\n");
  const visit = (node) => {
    const parts = node.getChildren(file);
    if (parts.length > 0) {
      parts.forEach(visit);
      return;
    }
    const start = node.getStart(file);
    for (const match of code.slice(start, node.end).matchAll(/[^\P{L}A-Za-z]/gu)) {
      const { line } = file.getLineAndCharacterOfPosition(start + match.index);
      if (!/\/\/ letters: \S/.test(lines[line])) {
        found.push(`${name}:${line + 1}: ${lines[line].trim().slice(0, 100)}`);
      }
    }
  };
  visit(file);
  return found;
}

test("no words of a language in the code", () => {
  assert.equal(foreignLetters("a.tsx", 'const a = <p title="ok">Schließen</p>; // für\n/* ü */ const b = `ä`;\nconst c = "ß"; // letters: a reason\n"…·✓";').length, 2);
  const files = ["src", "public", "scripts"].flatMap((dir) =>
    readdirSync(dir, { recursive: true }).map((name) => `${dir}/${name}`).filter((name) => /\.(tsx?|m?js)$/.test(name) && !/\.test\./.test(name)),
  );
  assert.ok(files.length > 80);
  assert.deepEqual(files.flatMap((name) => foreignLetters(name, readFileSync(name, "utf8"))), []);
});
