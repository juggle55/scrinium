// Puts a smaller copy next to each built file that gets much smaller, for the server to
// pick from, see internal/server/compressed.go. Fonts and PNG are compressed already.
import { readdirSync, readFileSync, writeFileSync } from "node:fs";
import { extname, join } from "node:path";
import { pathToFileURL } from "node:url";
import { brotliCompressSync, constants, gzipSync } from "node:zlib";

const kinds = [".js", ".css", ".svg", ".json", ".txt"];

/** Below this, the answer fits into one packet anyway. */
const worthIt = 1024;

export function compress(folder) {
  for (const entry of readdirSync(folder, { recursive: true, withFileTypes: true })) {
    const path = join(entry.parentPath, entry.name);
    if (!entry.isFile() || !kinds.includes(extname(path))) {
      continue;
    }
    const plain = readFileSync(path);
    if (plain.length < worthIt) {
      continue;
    }
    writeFileSync(`${path}.br`, brotliCompressSync(plain, { params: { [constants.BROTLI_PARAM_SIZE_HINT]: plain.length } }));
    writeFileSync(`${path}.gz`, gzipSync(plain, { level: 9 }));
  }
}

if (import.meta.url === pathToFileURL(process.argv[1]).href) {
  compress("dist");
}
