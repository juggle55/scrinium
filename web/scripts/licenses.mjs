// Writes the licences of everything that is in Scrinium: the names into src/licenses.json, for the page
// "About Scrinium", and their texts into public/licenses.txt. After a change of a dependency: make licenses
//
// The tests ask for the parts that they can see, and compare them with the list: see licenses.test.mjs
// for the packages from npm, and internal/server/licenses_test.go for those of Go.

import { execFileSync } from "node:child_process";
import { existsSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const web = fileURLToPath(new URL("..", import.meta.url));
const root = join(web, "..");
const read = (...path) => readFileSync(join(...path), "utf8").replaceAll("\r\n", "\n").trim();

/** Which licence a text is. An unknown one is a reason to look. */
function kind(name, text) {
  if (/SIL OPEN FONT LICENSE/i.test(text)) return "OFL 1.1";
  if (/Permission is hereby granted, free of charge/.test(text)) return "MIT";
  if (/Redistribution and use in source and binary forms/.test(text)) {
    return /Neither the name|names? of (its|the) (contributors|copyright holders?)/.test(text) ? "BSD 3-Clause" : "BSD 2-Clause";
  }
  throw new Error(`${name}: which licence is that?\n${text.slice(0, 300)}`);
}

/** The licence in a folder, and those of what it has taken from others. A logo is not in Scrinium. */
function licences(name, dir) {
  const files = readdirSync(dir).filter((f) => /^(licen[sc]e|copying|notice)/i.test(f) && !/logo/i.test(f));
  const main = files.find((f) => /^(licen[sc]e|copying)(\.(md|txt))?$/i.test(f));
  if (!main) throw new Error(`${name} has no licence in ${dir}`);
  const texts = [main, ...files.filter((f) => f !== main)].map((f) => read(dir, f));
  return { licence: kind(name, texts[0]), text: texts.join("\n\n") };
}

/** What the browser gets: the dependencies, and theirs, and the styles that Tailwind writes. */
export function fromNpm() {
  const found = new Map();
  const add = (name) => {
    if (found.has(name)) return;
    const dir = join(web, "node_modules", name);
    const { version, dependencies = {} } = JSON.parse(read(dir, "package.json"));
    found.set(name, { name, version, dir });
    if (name !== "tailwindcss") Object.keys(dependencies).forEach(add);
  };
  Object.keys(JSON.parse(read(web, "package.json")).dependencies).forEach(add);
  add("tailwindcss");
  return [...found.values()];
}

function fromGo() {
  const go = (...args) => execFileSync("go", args, { cwd: root, encoding: "utf8", env: { ...process.env, CGO_ENABLED: "0", GOOS: "linux" } });
  const modules = go("list", "-deps", "-f", "{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}", "./cmd/scrinium");
  // Go itself without a version: it is that of whoever builds.
  return [{ name: "Go", version: "", dir: go("env", "GOROOT").trim() }, ...[...new Set(modules.split("\n").filter(Boolean))].map((line) => ({ name: line.split(" ")[0], version: line.split(" ")[1], dir: line.split(" ").slice(2).join(" ") }))];
}

if (import.meta.url === pathToFileURL(process.argv[1]).href) {
  const font = { name: "Inter", version: "4.1", licence: "OFL 1.1", text: read(web, "src/fonts/InterVariable-LICENSE.txt") };
  const parts = [...[...fromGo(), ...fromNpm()].map(({ name, version, dir }) => ({ name, version, ...licences(name, dir) })), font];
  const shown = ({ name }) => name.replace(/^github\.com\//, "").replace(/^@/, "").toLowerCase(); // as on the page
  parts.sort((a, b) => shown(a).localeCompare(shown(b), "en"));
  const own = read(root, "LICENSE");
  writeFileSync(join(web, "src/licenses.json"), JSON.stringify({ own, parts: parts.map(({ name, version, licence }) => ({ name, version, licence })) }, null, 2) + "\n");
  const chapter = (title, text) => `${"=".repeat(80)}\n${title}\n${"=".repeat(80)}\n\n${text}\n`;
  writeFileSync(
    join(web, "public/licenses.txt"),
    [chapter("Scrinium (MIT)", own), ...parts.map((p) => chapter(`${[p.name, p.version].filter(Boolean).join(" ")} (${p.licence})`, p.text))].join("\n"),
  );
  console.log(`${parts.length} parts: ${[...new Set(parts.map((p) => p.licence))].join(", ")}`);
}
