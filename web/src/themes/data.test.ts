import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { contrast, luminance, over } from "./color.ts";
import { filled, nextColor, onButton, palette, shades, tagShare } from "./data.ts";

const pages = ["surface-side", "surface-list", "surface-read", "surface-raised"];
const chosen = ["surface-rail", "selected"];
// Also what users may pick: yellow, light grey, black, white, and no colour at all.
const picked = [...palette, "#ffee00", "#d3d3d3", "#000000", "#ffffff", "#1f4e79", ""];

const looks = ["scrinium", "neutral", "contrast"].flatMap((id) =>
  readFileSync(new URL(`${id}.css`, import.meta.url), "utf8")
    .split("[data-theme=")
    .slice(1)
    .map((block, i) => {
      const color = (name: string) => new RegExp(`--${name}: (#[0-9A-Fa-f]{6});`).exec(block)![1];
      return { name: `${id}, ${i ? "dark" : "light"}`, clear: id === "contrast", pages: pages.map(color), chosen: chosen.map(color), read: color("surface-read") };
    }),
);

test("the colour of an account can be seen in every theme", () => {
  assert.equal(looks.length, 6);
  for (const { name, ...look } of looks) {
    const [shape, text] = look.clear ? [4.5, 7] : [3, 4.5];
    for (const color of picked) {
      const { dot, tag } = shades(color, look);
      for (const surface of [...look.pages, ...look.chosen]) {
        assert.ok(contrast(dot, surface) >= shape, `${name}: the dot ${dot} for ${color} on ${surface}`);
      }
      assert.ok(contrast(tag.color, tag.backgroundColor) >= text, `${name}: the tag for ${color}`);
    }
  }
});

test("a colour that can be seen already stays as it is", () => {
  const light = looks[0];
  for (const color of palette) {
    const { dot, tag } = shades(color, light);
    assert.equal(dot, color);
    assert.equal(tag.backgroundColor, over(color, tagShare, light.read));
  }
});

test("white initials can be read on every button", () => {
  for (const color of palette) {
    assert.equal(shades(color, looks[0]).button, color);
  }
  for (const look of looks) {
    for (const color of picked) {
      assert.ok(contrast(shades(color, look).button, onButton) >= (look.clear ? 7 : 4.5), `${look.name}: ${color}`);
    }
  }
});

test("the next account gets a colour that is not in use", () => {
  assert.equal(nextColor([]), palette[0]);
  assert.equal(nextColor([palette[0].toUpperCase(), "#123456"]), palette[1]);
  assert.equal(nextColor(palette), palette[0]);
  assert.equal(nextColor([...palette, palette[0]]), palette[1]);
});

test("text stays readable on every colour of a calendar", () => {
  assert.deepEqual(filled("#3366cc80"), { backgroundColor: "#3366cc", color: "#ffffff" });
  assert.equal(filled("#ffee00").color, "#000000");
  assert.equal(filled("").backgroundColor, "#1f4e79");
  assert.equal(filled("red;background:url(x)").backgroundColor, "#1f4e79");
  for (let i = 0; i < 0x1000; i++) {
    const color = "#" + i.toString(16).padStart(3, "0").replace(/./g, "$&$&");
    const c = filled(color);
    const [a, b] = [luminance(c.backgroundColor), luminance(c.color)].sort((x, y) => y - x);
    assert.ok((a + 0.05) / (b + 0.05) >= 4.5, color);
  }
});
