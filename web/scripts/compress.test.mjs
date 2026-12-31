import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { brotliDecompressSync, gunzipSync } from "node:zlib";
import { compress } from "./compress.mjs";

test("what gets smaller has both copies, with the same in them", () => {
  const folder = mkdtempSync(join(tmpdir(), "scrinium-compress-"));
  try {
    const long = "ein langer Text mit Umlauten: äöü\n".repeat(200);
    mkdirSync(join(folder, "assets"));
    for (const [name, content] of Object.entries({ "assets/app.js": long, "licenses.txt": long, "small.js": "1", "icon.png": long, "assets/font.woff2": long, "index.html": long })) {
      writeFileSync(join(folder, name), content);
    }
    compress(folder);
    const files = readdirSync(folder, { recursive: true }).filter((name) => /\.(br|gz)$/.test(name));
    assert.deepEqual(files.sort(), ["assets/app.js.br", "assets/app.js.gz", "licenses.txt.br", "licenses.txt.gz"]);
    assert.equal(brotliDecompressSync(readFileSync(join(folder, "assets/app.js.br"))).toString(), long);
    assert.equal(gunzipSync(readFileSync(join(folder, "assets/app.js.gz"))).toString(), long);
    assert.ok(readFileSync(join(folder, "assets/app.js.br")).length < long.length / 10);
  } finally {
    rmSync(folder, { recursive: true });
  }
});
