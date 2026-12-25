import test from "node:test";
import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";

const file = (name: string) => new URL(`../public${name}`, import.meta.url);

test("the icons in the manifest and in index.html exist and have the size they claim", () => {
  const manifest = JSON.parse(readFileSync(file("/manifest.json"), "utf8")) as { icons: { src: string; sizes: string; purpose: string }[] };
  const html = readFileSync(new URL("../index.html", import.meta.url), "utf8");
  const linked = [...html.replace(/<link rel="preload"[^>]*>/, "").matchAll(/<link [^>]*?(?:sizes="([^"]*)" )?href="([^"]*)"/g)].map(([, sizes = "any", src]) => ({ src, sizes }));
  assert.equal(linked.length, 4);
  for (const { src, sizes } of [...manifest.icons, ...linked]) {
    assert.ok(existsSync(file(src)), src);
    if (sizes !== "any") {
      const png = readFileSync(file(src));
      assert.equal(`${png.readUInt32BE(16)}x${png.readUInt32BE(20)}`, sizes, src);
    }
  }
  for (const [purpose, sizes] of [["any", "192x192"], ["any", "512x512"], ["maskable", "512x512"]]) {
    assert.ok(manifest.icons.some((i) => i.purpose === purpose && i.sizes === sizes), `${purpose} ${sizes}`);
  }
});
