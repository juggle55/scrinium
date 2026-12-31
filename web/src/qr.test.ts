// Whether a phone can read the codes, only a phone knows. These compare the parts with the standard, and read whole codes back.

import assert from "node:assert/strict";
import test from "node:test";
import { alignment, correction, formatBits, frame, masks, places, qrCode, versionBits } from "./qr.ts";

test("error correction is that of the example in the standard", () => {
  // ISO/IEC 18004, annex I: "01234567" in version 1-M.
  const data = [0x10, 0x20, 0x0c, 0x56, 0x61, 0x80, 0xec, 0x11, 0xec, 0x11, 0xec, 0x11, 0xec, 0x11, 0xec, 0x11];
  assert.deepEqual(correction(data, 10), [0xa5, 0x24, 0xd4, 0xc1, 0xed, 0x36, 0xc7, 0x87, 0x2c, 0x55]);
});

test("what a code says about itself is in the tables of the standard", () => {
  const forM = ["101010000010010", "101000100100101", "101111001111100", "101101101001011", "100010111111001", "100000011001110", "100111110010111", "100101010100000"];
  assert.deepEqual(masks.map((_, mask) => formatBits(mask).toString(2)), forM);
  assert.equal(versionBits(7).toString(2).padStart(18, "0"), "000111110010010100");
  assert.equal(versionBits(10).toString(2).padStart(18, "0"), "001010010011010011");
  assert.deepEqual([alignment(1), alignment(2), alignment(7), alignment(10)], [[], [6, 18], [6, 22, 38], [6, 28, 50]]);
});

/** Codewords of the versions 1 to 10, and those for data in level M, from the tables of the standard. */
const all = [26, 44, 70, 100, 134, 172, 196, 242, 292, 346];
const forData = [16, 28, 44, 64, 86, 108, 124, 154, 182, 216];
/** How long the blocks are, and how many of each. */
const blocks = [[[16, 1]], [[28, 1]], [[44, 1]], [[32, 2]], [[43, 2]], [[27, 4]], [[31, 4]], [[38, 2], [39, 2]], [[36, 3], [37, 2]], [[43, 4], [44, 1]]];

/** Reads a code: its mask, the blocks, their correction, and the text. */
function read(grid: boolean[][]): { version: number; text: string } {
  const size = grid.length;
  const version = (size - 17) / 4;
  let format = 0;
  for (const [x, y] of [[0, 8], [1, 8], [2, 8], [3, 8], [4, 8], [5, 8], [7, 8], [8, 8], [8, 7], [8, 5], [8, 4], [8, 3], [8, 2], [8, 1], [8, 0]]) {
    format = format * 2 + Number(grid[y][x]);
  }
  const mask = masks.findIndex((_, m) => formatBits(m) === format);
  assert.ok(mask >= 0);
  const fixed = frame(version, mask);
  fixed.forEach((row, y) => row.forEach((on, x) => on !== undefined && assert.equal(grid[y][x], on)));
  let bits = "";
  for (const [x, y] of places(fixed)) {
    bits += Number(grid[y][x] !== masks[mask](x, y));
  }
  assert.equal(Math.floor(bits.length / 8), all[version - 1]);
  const words = bits.match(/.{8}/g)!.map((b) => parseInt(b, 2));

  const lengths = blocks[version - 1].flatMap(([length, count]) => Array<number>(count).fill(length));
  const parts = lengths.map(() => [] as number[]);
  let at = 0;
  for (let i = 0; i < Math.max(...lengths); i++) {
    lengths.forEach((length, b) => i < length && parts[b].push(words[at++]));
  }
  assert.equal(at, forData[version - 1]);
  const extra = (all[version - 1] - at) / lengths.length;
  const corrections = lengths.map(() => [] as number[]);
  for (let i = 0; i < extra * lengths.length; i++) {
    corrections[i % lengths.length].push(words[at++]);
  }
  parts.forEach((part, b) => assert.deepEqual(correction(part, extra), corrections[b]));

  const data = parts.flat().map((w) => w.toString(2).padStart(8, "0")).join("");
  assert.equal(data.slice(0, 4), "0100");
  const start = version < 10 ? 12 : 20;
  const length = parseInt(data.slice(4, start), 2);
  const bytes = data.slice(start, start + 8 * length).match(/.{8}/g)!.map((b) => parseInt(b, 2));
  return { version, text: new TextDecoder().decode(new Uint8Array(bytes)) };
}

test("codes of every size can be read back", () => {
  const seen = new Set<number>();
  for (let length = 1; length <= 213; length += 4) {
    const text = "otpauth://totp/Scrinium:grüße?".repeat(8).slice(0, length - 1) + "ß".slice(0, 1);
    if (new TextEncoder().encode(text).length <= 213) {
      const { version, text: got } = read(qrCode(text));
      assert.equal(got, text);
      seen.add(version);
    }
  }
  assert.deepEqual([...seen], [1, 2, 3, 4, 5, 6, 7, 8, 9, 10]);
  assert.equal(read(qrCode("x".repeat(213))).version, 10);
  assert.throws(() => qrCode("x".repeat(214)));
});

test("the squares are where readers look for them", () => {
  const grid = qrCode("otpauth://totp/x");
  const row = (y: number, from: number) => grid[y].slice(from, from + 8).map(Number).join("");
  const last = grid.length - 7;
  assert.deepEqual([0, 1, 2, 6, 7].map((y) => row(y, 0)), ["11111110", "10000010", "10111010", "11111110", "00000000"]);
  assert.deepEqual([0, 1, 2, 6].map((y) => row(y, last - 1)), ["01111111", "01000001", "01011101", "01111111"]);
  assert.deepEqual([last, last + 1, last + 2, last + 6].map((y) => row(y, 0)), ["11111110", "10000010", "10111010", "11111110"]);
});
