import test from "node:test";
import assert from "node:assert/strict";
import type { RichText } from "./apiTypes.ts";
import * as r from "./richText.ts";

/** "* item", "1 item", "# heading", "| code", "> quoted"; *bold* with stars, [ ] is the selection. */
function read(text: string): r.State {
  let from: r.Point | undefined;
  let to: r.Point | undefined;
  const doc: RichText = text.split("/").map((line, block) => {
    const m = /^(>*)( *)([*1#|] )?(.*)$/s.exec(line)!;
    const kind = ({ "* ": "bullet", "1 ": "number", "# ": "heading", "| ": "code" } as const)[m[3] ?? ""] ?? "text";
    let offset = 0;
    let bold = false;
    const spans: { text: string; bold?: boolean }[] = [];
    for (const c of m[4]) {
      if (c === "[") {
        from = { block, offset };
      } else if (c === "]") {
        to = { block, offset };
      } else if (c === "*") {
        bold = !bold;
      } else {
        spans.push({ text: c, bold });
        offset++;
      }
    }
    return { kind, ...(m[1] && { quote: m[1].length }), ...(m[2] && { level: m[2].length }), spans: r.merge(spans) };
  });
  return { doc, range: { from: from ?? to!, to: to ?? from! } };
}
function write({ doc, range }: r.State): string {
  return doc
    .map((b, i) => {
      let offset = 0;
      let text = "";
      const place = () => {
        if (!r.isCaret(range) && range.from.block === i && range.from.offset === offset) text += "[";
        if (range.to.block === i && range.to.offset === offset) text += "]";
      };
      place();
      for (const s of b.spans) {
        text += s.bold ? "*" : "";
        for (const c of s.text) {
          text += c;
          offset += c.length;
          place();
        }
        text += s.bold ? "*" : "";
      }
      return `${">".repeat(b.quote ?? 0)}${" ".repeat(b.level ?? 0)}${{ text: "", bullet: "* ", number: "1 ", heading: "# ", code: "| " }[b.kind]}${text}`;
    })
    .join("/");
}
const check = (name: string, before: string, f: (s: r.State) => r.State, after: string) => assert.equal(write(f(read(before))), after, name);

test("writing and deleting", () => {
  check("in a line", "ab]c", (s) => r.insertText(s, "x"), "abx]c");
  check("in place of a selection", "a[b/c]d", (s) => r.insertText(s, "x"), "ax]d");
  check("goes on in bold", "*ab]*c", (s) => r.insertText(s, "x"), "*abx]*c");
  check("in place of bold", "a*[b]*", (s) => r.insertText(s, "x"), "a*x]*");
  check("at the start of a line", "a/]b", r.deleteAtStart, "a]b");
  check("behind an empty line", "/# ]b", (s) => r.deleteAtStart(r.deleteAtStart(s)), "]b");
  check("at the start of an item", "* a/ * ]b", r.deleteAtStart, "* a/* ]b");
  check("an item becomes a line", "* ]b", r.deleteAtStart, "]b");
  check("a quotation ends", "a/>]b", r.deleteAtStart, "a/]b");
  check("the very first place", "]b", r.deleteAtStart, "]b");
  check("everything", "[a/* b/# c]", r.removeRange, "]");
});

test("new lines", () => {
  check("in the middle", "a*b]c*", r.splitBlock, "a*b*/]*c*");
  check("after a heading", "# a]", r.splitBlock, "# a/]");
  check("in a heading", "# a]b", r.splitBlock, "# a/# ]b");
  check("in a list", "* a]", r.splitBlock, "* a/* ]");
  check("out of a list", "* a/* ]", r.splitBlock, "* a/]");
  check("out of an inner list", "* a/ * ]", r.splitBlock, "* a/* ]");
  check("in a quotation", ">a]b", r.splitBlock, ">a/>]b");
  check("an answer in between", ">a/>]/>b", r.splitBlock, ">a/]/>b");
});

test("formatting", () => {
  const bold = (s: r.State) => r.toggleMark(s, "bold");
  check("on", "a[b/c]d", bold, "a[*b*/*c]*d");
  check("off", "a*[b]*", bold, "a[b]");
  check("on if only a part has it", "[a*b*]", bold, "[*ab]*");
  check("not in code", "| [ab]", bold, "| [ab]");
  check("list", "[a/b]", (s) => r.toggleKind(s, "bullet"), "* [a/* b]");
  check("list off", "* [a/* b]", (s) => r.toggleKind(s, "bullet"), "[a/b]");
  check("another list", "* [a/b]", (s) => r.toggleKind(s, "number"), "1 [a/1 b]");
  check("code loses bold", "*a]*", (s) => r.toggleKind(s, "code"), "| a]");
  check("quotation", "[a/>b]", r.toggleQuote, ">[a/>>b]");
  check("quotation off", ">[a/>>b]", r.toggleQuote, "[a/>b]");
  check("inwards", "* a/* ]b", (s) => r.indent(s, 1), "* a/ * ]b");
  check("only below another item", "* ]a", (s) => r.indent(s, 1), "* ]a");
  check("outwards", "* a/ * ]b", (s) => r.indent(s, -1), "* a/* ]b");
  assert.equal(r.markers(read("1 a/1 b/ * c/1 d/x/1 e]").doc).join(), "1.,2.,•,3.,,1.");
});

test("inserting formatted text", () => {
  const paste = (text: string) => (s: r.State) => r.insertDoc(s, read(`${text}]`).doc);
  check("a word", "a]b", paste("*x*"), "a*x]*b");
  check("lines", "a]b", paste("x/* y/z"), "ax/* y/z]b");
  check("into an empty line", "a/]", paste("* x/* y"), "a/* x/* y]");
  check("one item into an empty line", "]", paste("* x"), "* x]");
  check("into a quotation", ">a]b", paste("x/>y"), ">ax/>>y]b");
  assert.equal(write({ doc: r.copyRange(read("a[b/* *c*/d]e").doc, read("a[b/* *c*/d]e").range), range: r.at(0, 0) }), "]b/* *c*/d");
});

test("links", () => {
  const link = "https://x.test/";
  const first = r.setLink(read("a[b]c"), link);
  assert.equal(JSON.stringify(first.doc[0].spans), `[{"text":"a"},{"text":"b","link":"${link}"},{"text":"c"}]`);
  assert.equal(r.linkAt(first.doc, r.at(0, 1)), link);
  assert.deepEqual(r.looksAt(first.doc, { block: 0, offset: 2 }), {}); // does not go on
  assert.equal(JSON.stringify(r.setLink({ ...first, range: r.at(0, 2) }, "").doc[0].spans), `[{"text":"abc"}]`);
  assert.equal(JSON.stringify(r.setLink(read("a]"), "mailto:b@x.test").doc[0].spans), `[{"text":"a"},{"text":"b@x.test","link":"mailto:b@x.test"}]`);
  for (const [input, want] of [
    ["x.test/a", "https://x.test/a"], [" https://x.test ", "https://x.test"], ["a@x.test", "mailto:a@x.test"], ["javascript:alert(1)", ""], ["JavaScript://x.test/%0aalert(1)", ""],
    ["data:text/html,x", ""], ["/api/v1", ""], ["word", ""], ["https://", ""], ["http://a b", ""], ["file:///etc", ""],
  ]) {
    assert.equal(r.cleanLink(input), want, input);
  }
});

test("only the structure comes from elsewhere", () => {
  const doc = r.cleanDoc([null, 3, { kind: "script", quote: 99, level: -1, onclick: "x", spans: [{ text: "a", link: "javascript:x", bold: "yes" }, { text: 5 }, null] }, { kind: "bullet", level: 2, spans: "x" }]);
  assert.equal(JSON.stringify(doc), '[{"kind":"text","spans":[]},{"kind":"text","spans":[]},{"kind":"text","quote":10,"spans":[{"text":"a"}]},{"kind":"bullet","level":2,"spans":[]}]');
  assert.deepEqual(r.cleanDoc("x"), []);
});

test("whatever is done, the text and the selection stay valid", () => {
  let seed = 1;
  const random = (n: number) => (seed = (seed * 48271) % 2147483647) % n;
  const actions: ((s: r.State) => r.State)[] = [
    (s) => r.insertText(s, "xy"), r.splitBlock, r.removeRange, r.deleteAtStart, (s) => r.toggleMark(s, "bold"), (s) => r.toggleMark(s, "code"), (s) => r.toggleKind(s, "bullet"),
    (s) => r.toggleKind(s, "code"), r.toggleQuote, (s) => r.indent(s, 1), (s) => r.indent(s, -1), (s) => r.setLink(s, "https://x.test"), (s) => r.setLink(s, ""), (s) => r.insertDoc(s, read("a/* *b*/c]").doc),
  ];
  let state = read("]");
  for (let i = 0; i < 20_000; i++) {
    const a = r.clamp(state.doc, { block: random(state.doc.length), offset: random(12) });
    const b = r.clamp(state.doc, { block: Math.min(a.block + random(3), state.doc.length - 1), offset: random(12) });
    const range = a.block < b.block || a.offset <= b.offset ? { from: a, to: b } : { from: b, to: a };
    state = actions[random(actions.length)]({ doc: state.doc, range });
    if (state.doc.length > 40) {
      state = r.removeRange({ doc: state.doc, range: { from: { block: 5, offset: 0 }, to: { block: 35, offset: 0 } } });
    }
    assert.ok(state.doc.length > 0);
    assert.deepEqual(r.clamp(state.doc, state.range.from), state.range.from);
    assert.deepEqual(r.clamp(state.doc, state.range.to), state.range.to);
    for (const x of state.doc) {
      assert.deepEqual(r.merge(x.spans), x.spans);
    }
  }
});
