// What the files are called.

import assert from "node:assert/strict";
import { readdirSync } from "node:fs";
import test from "node:test";
import { fileURLToPath } from "node:url";

// On a Mac and on Windows, "./Tags" is also tags.ts, which is tried before Tags.tsx. Then the page stays empty there.
test("no two files have the same name but for the case", () => {
  const twins = [];
  for (const folder of ["src", "scripts"]) {
    const seen = new Map();
    for (const file of readdirSync(fileURLToPath(new URL(`../${folder}`, import.meta.url)), { recursive: true, withFileTypes: true })) {
      if (file.isFile()) {
        const path = `${file.parentPath}/${file.name.replace(/\.[a-z]+$/, "")}`;
        const other = seen.get(path.toLowerCase());
        if (other && other !== path) {
          twins.push(`${other} and ${path}`);
        }
        seen.set(path.toLowerCase(), path);
      }
    }
  }
  assert.deepEqual(twins, []);
});
