// What the README and the pages in docs/ point to, list and show.

import assert from "node:assert/strict";
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { files as icons } from "./icons.mjs";

const root = fileURLToPath(new URL("../../", import.meta.url));
const read = (path) => readFileSync(join(root, path), "utf8");
/** All files in a folder and the folders in it. */
const within = (folder) => readdirSync(join(root, folder), { recursive: true }).map((f) => join(folder, f)).filter((f) => statSync(join(root, f)).isFile());
/** The files next to each other in a folder. */
const inside = (folder) => readdirSync(join(root, folder)).map((f) => join(folder, f)).filter((f) => statSync(join(root, f)).isFile());

const pages = [...inside("."), ...inside("deploy"), ...within("docs")].filter((f) => f.endsWith(".md"));
const withoutCode = (text) => text.replace(/^ *```[\s\S]*?^ *```$/gm, "").replace(/`[^`\n]*`/g, "``");

/** What GitHub makes of the headings of a page, to link to them. */
function anchors(path) {
  const seen = new Map();
  return new Set(
    [...read(path).replace(/^ *```[\s\S]*?^ *```$/gm, "").matchAll(/^#{1,6} +(.+?) *$/gm)].map(([, heading]) => {
      const name = heading.replace(/\[([^\]]*)\]\([^)]*\)/g, "$1").toLowerCase().replace(/[^\p{L}\p{N}\p{M}_ -]/gu, "").replaceAll(" ", "-");
      const n = seen.get(name) ?? 0;
      seen.set(name, n + 1);
      return n ? `${name}-${n}` : name;
    }),
  );
}

test("every link in the docs leads somewhere", () => {
  const broken = [];
  let checked = 0;
  for (const page of pages) {
    const text = withoutCode(read(page));
    const targets = [...text.matchAll(/\]\(([^)\s]+)\)/g), ...text.matchAll(/(?:src|srcset|href)="([^"]+)"/g)].map((m) => m[1]);
    for (const target of targets.filter((to) => !/^(https?|mailto):/.test(to))) {
      const [path, anchor] = target.split("#");
      const file = path ? relative(root, resolve(root, dirname(page), decodeURI(path))) || "." : page;
      checked++;
      if (!existsSync(join(root, file)) || (anchor && !(file.endsWith(".md") && anchors(file).has(anchor)))) {
        broken.push(`${page}: ${target}`);
      }
    }
  }
  assert.deepEqual(broken, []);
  assert.ok(checked > 200, String(checked));
});

test("the pages that the program and its files name are there", () => {
  const named = [...["cmd", "internal", "dev", "web/src", "web/scripts", ".github"].flatMap(within), ...inside("web/locales"), ...inside("deploy"), "CLAUDE.md", "Makefile", "Containerfile"];
  const missing = named.flatMap((f) => [...read(f).matchAll(/\bdocs\/[\w/-]+\.md\b/g)].filter(([page]) => !existsSync(join(root, page))).map(([page]) => `${f}: ${page}`));
  assert.deepEqual(missing, []);
});

test("docs/configuration.md has every setting, and no other", () => {
  const [own, compose] = read("docs/configuration.md").split("## Only with Docker Compose");
  const rows = (text) => [...text.matchAll(/^\| `(\w+)` \|/gm)].map((m) => m[1]).sort();
  const sorted = (names) => [...new Set(names)].sort();

  // Go reads them with env(), os.Getenv() or os.LookupEnv(), and those for Google and Microsoft with a prefix.
  const code = ["cmd", "internal"].flatMap(within).filter((f) => f.endsWith(".go") && !f.endsWith("_test.go") && !/\/\w+test\//.test(f)).map(read).join("\n");
  const asked = [...code.matchAll(/\b(?:env|os\.Getenv|os\.LookupEnv)\("(\w+)"/g)].map((m) => m[1]);
  const prefixes = [...code.matchAll(/oauthClient\("\w+", "(\w+)"/g)].map((m) => m[1]);
  const ends = [...code.matchAll(/\benv\(prefix ?\+ ?"(\w+)"/g)].map((m) => m[1]);
  assert.ok(asked.length > 5 && prefixes.length === 2 && ends.length === 2, "the code reads its settings in another way now: change this test");
  assert.deepEqual(rows(own), sorted([...asked, ...prefixes.flatMap((p) => ends.map((e) => p + e))].filter((name) => name.startsWith("SCRINIUM_"))));

  const files = inside("deploy").filter((f) => /compose.*\.yaml$/.test(f)).map(read).join("\n");
  assert.deepEqual(rows(compose), sorted([...files.matchAll(/\$\{(\w+)/g)].map((m) => m[1])));
});

test("the icons of the README are those of Scrinium", () => {
  const folder = "docs/images/icons";
  assert.deepEqual(readdirSync(join(root, folder)).sort(), Object.keys(icons).sort(), "run make pictures");
  for (const [name, svg] of Object.entries(icons)) {
    assert.equal(read(join(folder, name)), svg, `${name}: run make pictures`);
  }
});

test("every picture of the README can also be read, and together they are small", () => {
  const readme = read("README.md");
  const pictures = [...readme.matchAll(/<img [^>]*>/g)].map(([tag]) => tag);
  // The icons only repeat the word below them, so they say nothing.
  assert.deepEqual(pictures.filter((tag) => !/alt="[^"]+"/.test(tag) && !(tag.includes("/icons/") && tag.includes('alt=""'))), []);
  const size = readdirSync(join(root, "docs/images")).filter((f) => f.endsWith(".png")).reduce((all, f) => all + statSync(join(root, "docs/images", f)).size, 0);
  assert.ok(size < 2e6, `${size} bytes`);
});
