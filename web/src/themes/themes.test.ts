import test from "node:test";
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { contrast, over, parse } from "./color.ts";
import { className, tokenNames, tokens, type Token } from "./tokens.ts";

const dir = new URL("./", import.meta.url);
const ids = readdirSync(dir).filter((name) => name.endsWith(".css")).map((name) => name.replace(".css", ""));
const modes = ["light", "dark"] as const;

/** The colours of a theme in one mode, from its file. */
function read(id: string, mode: (typeof modes)[number]): Record<string, string> {
  const css = readFileSync(new URL(`${id}.css`, dir), "utf8").replace(/\/\*[\s\S]*?\*\//g, "");
  const selector = `[data-theme="${id}"]${mode === "dark" ? '[data-mode="dark"]' : ""}`;
  const block = [...css.matchAll(/([^{}]+)\{([^{}]*)\}/g)].find(([, on]) => on.split(",").some((s) => s.trim() === selector));
  assert.ok(block, `${id}.css has no ${selector}`);
  return Object.fromEntries([...block![2].matchAll(/--([\w-]+):\s*([^;]+);/g)].map(([, name, value]) => [name, value.trim()]));
}

const themes = ids.flatMap((id) => modes.map((mode) => ({ id, mode, name: `${id}, ${mode}`, colors: read(id, mode) as Record<Token, string> })));

const pages: Token[] = ["surface-side", "surface-list", "surface-read", "surface-raised"];
const everywhere: Token[] = ["surface-rail", ...pages, "selected"];
/** How much a colour has to stand out: like text, or like a line or an icon. */
type Kind = "text" | "shape";

/** What is shown on what, and why. "over" is a colour that lies on the surface with some transparency. */
const pairs: { what: Token[]; on: Token[]; kind: Kind; why: string; over?: [Token, number] }[] = [
  { what: ["text", "text-muted"], on: everywhere, kind: "text", why: "text is everywhere, also in chosen rows" },
  { what: ["icon"], on: everywhere, kind: "text", why: "names in the bar at the bottom and in the drawer have this colour, too" },
  { what: ["accent-text"], on: ["selected", ...pages], kind: "text", why: "the chosen folder, and links in it" },
  { what: ["accent"], on: pages, kind: "text", why: "links" },
  { what: ["accent"], on: ["surface-rail", "selected"], kind: "shape", why: "the marker at the open part and the button that creates in the rail, the button for writing, the border of a row that takes what is dragged" },
  { what: ["on-accent"], on: ["accent"], kind: "text", why: "the main button, the chosen filter" },
  { what: ["on-count"], on: ["count"], kind: "text", why: "numbers of unread messages" },
  { what: ["on-danger"], on: ["danger"], kind: "text", why: "the button that deletes" },
  { what: ["danger", "warning", "success"], on: pages, kind: "text", why: "sentences about what went wrong, or well" },
  { what: ["danger"], on: ["selected", "surface-rail"], kind: "shape", why: "the icon for deleting over a chosen row" },
  { what: ["text"], on: pages, kind: "text", why: "boxes for errors", over: ["danger", 0.1] },
  { what: ["text"], on: pages, kind: "text", why: "boxes for warnings", over: ["warning", 0.1] },
  { what: ["mail-text", "calendar-text", "contacts-text", "tasks-text"], on: ["surface-rail"], kind: "text", why: "the chosen part at the bottom" },
  { what: ["mail", "calendar", "contacts", "tasks"], on: ["surface-rail", "selected", ...pages], kind: "shape", why: "icons of the parts, chosen ones on a field of their own" },
  { what: ["unread"], on: [...pages, "selected"], kind: "shape", why: "the dot in a row, also in the chosen one" },
  { what: ["line-strong"], on: pages, kind: "shape", why: "borders are all that shows where a field is" },
  { what: ["focus"], on: everywhere, kind: "shape", why: "the focus can be anywhere" },
  { what: tokenNames.filter((name) => name.startsWith("folder-")), on: [...pages, "selected"], kind: "shape", why: "icons of folders and actions" },
  { what: ["shared"], on: ["surface-rail", "surface-side"], kind: "shape", why: "the mark at a button of the rail and in the drawer" },
  { what: ["on-shared"], on: ["shared"], kind: "shape", why: "the icon in it" },
  { what: ["on-brand", "on-brand-muted"], on: ["surface-brand"], kind: "text", why: "the left half of the pages in front" },
];

const least = (id: string, kind: Kind) => (id === "contrast" ? { text: 7, shape: 4.5 } : { text: 4.5, shape: 3 })[kind];
/** Fainter by choice, as designed. Whoever needs clear borders has two other themes. */
const chosen: { [pair in string]?: number } = { "scrinium line-strong": 1.35 };

test("every theme sets every colour, for light and dark", () => {
  assert.deepEqual(ids.sort(), ["contrast", "neutral", "scrinium"]);
  for (const { name, colors } of themes) {
    assert.deepEqual(Object.keys(colors).sort(), [...tokenNames].sort(), name);
    for (const [token, value] of Object.entries(colors)) {
      assert.ok(parse(value) && value.length === 7, `${name}: ${token} is ${value}`);
    }
  }
});

test("everything can be read on what it is shown on", () => {
  const weak = themes.flatMap(({ id, name, colors }) =>
    pairs.flatMap(({ what, on, kind, why, over: layer }) =>
      what.flatMap((a) =>
        on.flatMap((b) => {
          const below = layer ? over(colors[layer[0]], layer[1], colors[b]) : colors[b];
          const has = contrast(colors[a], below);
          const needs = chosen[`${id} ${a}`] ?? least(id, kind);
          return has < needs ? [`${name}: ${a} on ${b}${layer ? ` with ${layer[0]}` : ""} has ${has.toFixed(2)}, not ${needs} (${why})`] : [];
        }),
      ),
    ),
  );
  assert.deepEqual(weak, []);
});

test("every colour is in the list of pairs", () => {
  const used = new Set(pairs.flatMap(({ what, on, over: layer }) => [...what, ...on, ...(layer ? [layer[0]] : [])]));
  // Faint on purpose: they are never the only thing that shows something.
  assert.deepEqual(tokenNames.filter((name) => !used.has(name)), ["line", "line-soft", "line-short", "shade"]);
});

test("contrast has clear lines, too", () => {
  for (const { id, name, colors } of themes.filter(({ id }) => id === "contrast")) {
    for (const on of pages) {
      for (const line of ["line", "line-soft", "line-short"] as const) {
        assert.ok(contrast(colors[line], colors[on]) >= least(id, "shape"), `${name}: ${line} on ${on}`);
      }
    }
  }
});

test("there is a class for every colour", () => {
  const css = readFileSync(new URL("../index.css", dir), "utf8");
  const inline = /@theme inline \{([^}]*)\}/.exec(css)?.[1] ?? "";
  const classes = [...inline.matchAll(/--color-([\w-]+): var\(--([\w-]+)\);/g)].map(([, name, token]) => [name, token]);
  assert.deepEqual(classes, tokenNames.map((token) => [className(token), token]));
  assert.ok(Object.values(tokens).every((about) => about.endsWith(".")));
});
