import assert from "node:assert/strict";
import test from "node:test";
import { exchangeInRich, exchangeSignature } from "./signature.ts";

const quote = "\n\nOn Monday, Bob wrote:\n> Hi\n> -- \n> A\n";
const forward = "\n\n---------- Weitergeleitete Nachricht ----------\nVon: Bob\n\nHi\n";

test("exchanges signatures", () => {
  for (const [name, text, old, next, want] of [
    ["another one", "\n\n-- \nA\nB", "A\nB", "C", "\n\n-- \nC"],
    ["below a text", "Hello\n\n-- \nA", "A", "C\nD", "Hello\n\n-- \nC\nD"],
    ["in an answer", `Yes\n\n-- \nA${quote}`, "A", "C", `Yes\n\n-- \nC${quote}`],
    ["the same one", "x\n\n-- \nA", "A", "A", "x\n\n-- \nA"],
    ["with characters that mean something", "\n\n-- \n$& (A)", "$& (A)", "$1", "\n\n-- \n$1"],
    ["edited", "\n\n-- \nA, now edited", "A", "C", "\n\n-- \nA, now edited"],
    ["deleted by the user", "Hello", "A", "C", "Hello"],
    ["none any more", "Hello\n\n-- \nA", "A", "", "Hello"],
    ["none any more in an answer", `\n\n-- \nA${quote}`, "A", "", quote],
    ["none before", "Hello", "", "C", "Hello\n\n-- \nC"],
    ["none before in an answer", `Yes${quote}`, "", "C", `Yes\n\n-- \nC${quote}`],
    ["none before in a forward", forward, "", "C", `\n\n-- \nC${forward}`],
    ["none before, but written by hand", "Hello\n-- \nMe", "", "C", "Hello\n-- \nMe"],
  ]) {
    assert.equal(exchangeSignature(text, old, next), want, name);
  }
});

test("there and back again changes nothing", () => {
  for (const text of ["", "Hello", quote, `Yes${quote}`, forward]) {
    const other = exchangeSignature(text, "", "C");
    assert.ok(other !== text);
    assert.equal(exchangeSignature(other, "C", ""), text);
  }
});

test("exchanges signatures in formatted text", () => {
  const doc = [
    { kind: "heading" as const, spans: [{ text: "Hi" }] },
    { kind: "text" as const, spans: [] },
    { kind: "text" as const, spans: [{ text: "-- " }] },
    { kind: "text" as const, spans: [{ text: "Ada" }] },
    { kind: "text" as const, spans: [] },
    { kind: "bullet" as const, quote: 1, spans: [{ text: "old", bold: true }] },
  ];
  const next = exchangeInRich(doc, "Ada", "Shop\nBerlin");
  assert.equal(next.map((b) => b.spans.map((s) => s.text).join("")).join("|"), "Hi||-- |Shop|Berlin||old");
  assert.ok(next[0] === doc[0] && next[6] === doc[5]);
  assert.equal(exchangeInRich(next, "Shop\nBerlin", "").length, 3);
  assert.equal(exchangeInRich(doc, "Someone else", "x"), doc);
});
