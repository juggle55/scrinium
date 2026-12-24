import assert from "node:assert/strict";
import test from "node:test";
import { fixHeights, escapeHtml, fill, hasEarlier, page, printEarlier, printPage, printText } from "./frame.ts";

const html = '<p>Hi <img src="part:2"><img src="remote:0"></p><details><summary data-earlier></summary><blockquote>Old</blockquote></details>';

test("fills in images and the label", () => {
  const out = fill(html, new Map([["part:2", "data:image/png;base64,$&AA"]]), "Show <earlier> $&");
  assert.ok(out.includes('src="data:image/png;base64,$&AA"'));
  assert.ok(out.includes("data:image/svg+xml"));
  assert.ok(out.includes("<summary>Show &lt;earlier&gt; $&amp;</summary>"));
  assert.equal(hasEarlier(html), true);
  assert.equal(hasEarlier("<details><summary>x</summary></details>"), false);
});

test("nothing in the head can become HTML", () => {
  const evil = `</table><script>alert(1)</script>"'`;
  const out = printPage({ subject: evil, lines: [["From", evil], ["Cc", ""]] }, printText(evil));
  assert.equal(out.includes("<script>"), false);
  assert.equal(out.split(escapeHtml(evil)).length, 4);
  assert.equal(out.includes(">Cc<"), false);
  assert.ok(out.includes("default-src 'none'"));
  assert.ok(page("x").includes("default-src 'none'"));
});

test("prints with or without earlier messages", () => {
  assert.ok(printEarlier(html, false).includes("display: none"));
  const all = printEarlier(html, true);
  assert.equal(/details|summary/.test(all), false);
  assert.ok(all.endsWith("<div><blockquote>Old</blockquote></div>"));
  assert.equal(printEarlier("<p>x</p>", true), "<p>x</p>");
});

test("heights do not depend on the frame", () => {
  assert.equal(
    fixHeights('<p style="height: 120vh; width:50vw">5vh</p><p style="min-height:calc(100dvh - 2px)">style="1vh"</p>'),
    '<p style="height: 720px; width:50vw">5vh</p><p style="min-height:calc(600px - 2px)">style="1vh"</p>',
  );
});
