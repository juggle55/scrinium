import test from "node:test";
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";

// Colours are in this folder and nowhere else: components name what a colour is for.

const names = "slate|gray|zinc|neutral|stone|mauve|olive|mist|taupe|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose|brand";
const palette = new RegExp(`(?<![\\w-])(?:--)?(?:[a-z]+-)*(?:${names})-(?:\\d{2,3}|accent)(?![\\w-])|(?<![\\w-])[a-z]+-(?:black|white|brand)(?![\\w-])`, "g");
const values = /(?<![&\w])#(?:[\da-f]{8}|[\da-f]{6}|[\da-f]{3,4})(?![\w-])|\b(?:rgb|hsl|hwb|lab|lch|oklab|oklch)a?\(/gi;

const colorsIn = (code: string) => [...code.matchAll(palette), ...code.matchAll(values)].map(([found]) => found);

test("finds colours", () => {
  const all = ["text-zinc-500", "bg-red-600", "dark:hover:bg-sky-400/60", "!border-l-amber-300", "bg-white", "before:text-black/40", "var(--color-zinc-200)", "bg-brand", "text-brand-accent",
    "#fff", "#1F3A5F", "#1f3a5fcc", "rgb(1 2 3)", "rgba(0,0,0,.5)", "hsl(1 2% 3%)", "bg-[#abc]", "oklch(1 0 0)"];
  assert.deepEqual(all.filter((code) => colorsIn(`"${code}"`).length === 0), []);
  const fine = ["bg-surface-side", "text-on-accent", "&#39;", "/calendar#2026-12", "white-space: pre", "color-mix(in srgb, currentColor 7%, transparent)", "ref=#12"];
  assert.deepEqual(fine.flatMap(colorsIn), []);
});

test("no colours outside of the themes", () => {
  const src = new URL("../", import.meta.url);
  const files = readdirSync(src, { recursive: true }).filter((name) => /\.(tsx?|css|json)$/.test(name) && !/^themes[/\\]|\.test\.ts$/.test(name));
  assert.ok(files.length > 100);
  const found = files.flatMap((name) => {
    const lines = readFileSync(new URL(name, src), "utf8").split("\n");
    return lines.flatMap((line, i) => colorsIn(line).map((color) => `${name}:${i + 1}: ${color}`));
  });
  assert.deepEqual(found, []);
});

test("no sizes, corners and shadows that Tailwind has, but index.css does not", () => {
  // They would do nothing, and nobody would notice.
  const gone = /(?<![\w-])(?:text|rounded(?:-[a-z]{1,2})?|shadow)-(?:xs|sm|md|base|lg|[2-9]?xl)(?![\w-])/g;
  assert.deepEqual("text-sm md:text-base rounded-l-md shadow-xl rounded-2xl text-14 rounded-row".match(gone), ["text-sm", "text-base", "rounded-l-md", "shadow-xl", "rounded-2xl"]);
  const src = new URL("../", import.meta.url);
  const files = readdirSync(src, { recursive: true }).filter((name) => /\.tsx?$/.test(name) && !/\.test\.ts$/.test(name));
  assert.deepEqual(files.flatMap((name) => (readFileSync(new URL(name, src), "utf8").match(gone) ?? []).map((found) => `${name}: ${found}`)), []);
});
