// Compares the languages with English: `make locales`, also part of the tests.
// Everything has to be right in German, which the project keeps complete. Other
// languages may lack texts, but not have wrong ones. It also writes the
// pseudo-language, which shows what is still in the code.

import { mkdirSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { misfit, parse } from "../src/i18n/message.ts";

const complete = ["de"];

/** The texts by their path. What is no text is reported. */
export function flatten(content, wrong = [], path = "", texts = new Map()) {
  for (const [key, value] of Object.entries(content)) {
    const at = path ? `${path}.${key}` : key;
    if (typeof value === "string") {
      texts.set(at, value);
    } else if (typeof value === "object" && value !== null && !Array.isArray(value)) {
      flatten(value, wrong, at, texts);
    } else {
      wrong.push(`${at}: this has to be a text or an object`);
    }
  }
  return texts;
}

/** What is wrong with a language, what it lacks, and what English no longer has. */
export function compare(english, translated) {
  const wrong = [];
  const [source, texts] = [english, translated].map(({ meta: _meta, recognize: _recognize, ...areas }) => flatten(areas, wrong));
  const obsolete = [];
  for (const [key, text] of texts) {
    if (!source.has(key)) {
      obsolete.push(key);
      continue;
    }
    try {
      const reason = misfit(parse(source.get(key)), parse(text));
      if (reason) {
        wrong.push(`${key}: ${reason}`);
      }
    } catch (err) {
      wrong.push(`${key}: ${err.message}`);
    }
  }
  return { wrong, missing: [...source.keys()].filter((key) => !texts.has(key)), obsolete, total: source.size };
}

/** Every text in brackets and a third longer. Braces, quotes and the like stay as they are. */
export function pseudo({ meta: _meta, recognize: _recognize, ...areas }) {
  const change = (value) =>
    typeof value === "string"
      ? `⟦${value}${"~".repeat(Math.ceil(value.length / 3))}⟧`
      : Object.fromEntries(Object.entries(value).map(([key, inner]) => [key, change(inner)]));
  return { meta: { name: "⟦Pseudo⟧", dir: "ltr" }, ...change(areas) };
}

function main() {
  const dir = new URL("../locales/", import.meta.url);
  const read = (name) => JSON.parse(readFileSync(new URL(name, dir), "utf8"));
  const english = read("en.json");
  let failed = false;
  const report = (title, list) => list.length > 0 && console.log(`  ${title}:\n${list.map((line) => `    ${line}`).join("\n")}`);

  const own = compare(english, english);
  if (own.wrong.length > 0) {
    failed = true;
    console.log("en.json");
    report("wrong", own.wrong);
  }
  for (const name of readdirSync(dir).filter((name) => /^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*\.json$/.test(name) && name !== "en.json")) {
    const translated = read(name);
    if (!translated.meta?.name) {
      console.log(`${name}: only for recognising what other programs write`);
      if (Object.keys(translated).some((key) => key !== "recognize" && key !== "meta")) {
        console.log("  it has texts, but no meta.name, so nobody can choose it");
      }
      continue;
    }
    const { wrong, missing, obsolete, total } = compare(english, translated);
    console.log(`${name}: ${total - missing.length} of ${total} texts (${Math.floor((100 * (total - missing.length)) / total)} %)`);
    report("wrong", wrong);
    report("missing", missing);
    report("no longer in en.json", obsolete);
    failed ||= wrong.length > 0 || (complete.includes(name.replace(".json", "")) && missing.length + obsolete.length > 0);
  }
  mkdirSync(new URL("testdata/", dir), { recursive: true });
  writeFileSync(new URL("testdata/pseudo.json", dir), JSON.stringify(pseudo(english), null, 2) + "\n");
  process.exitCode = failed ? 1 : 0;
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main();
}
