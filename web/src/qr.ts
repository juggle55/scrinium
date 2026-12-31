// QR codes after ISO/IEC 18004, as far as Scrinium needs them: bytes, error correction level M, up to version 10. That
// is 213 characters, and a small part of what a library brings.

/** For the versions 1 to 10: how many codewords for error correction a block has, and how many blocks there are. */
const perBlock = [10, 16, 26, 18, 24, 16, 18, 22, 22, 26];
const blockCount = [1, 1, 1, 2, 2, 4, 4, 4, 5, 5];

const sizeOf = (version: number) => 17 + 4 * version;

/** Where the centres of the small squares are, in both directions. */
export function alignment(version: number): number[] {
  const last = sizeOf(version) - 7;
  return version === 1 ? [] : version < 7 ? [6, last] : [6, (6 + last) / 2, last];
}

/** How many modules are left for codewords, without the patterns and what is said about the code itself. */
function room(version: number): number {
  const squares = version === 1 ? 0 : version < 7 ? 1 : 6;
  // Those that lie on the dotted lines share five modules with them.
  const onLines = version < 7 ? 0 : 2;
  const dotted = 2 * (sizeOf(version) - 16);
  return sizeOf(version) ** 2 - 3 * 64 - 31 - dotted - 25 * squares + 5 * onLines - (version < 7 ? 0 : 36);
}

const codewords = (version: number) => Math.floor(room(version) / 8);
const dataCodewords = (version: number) => codewords(version) - perBlock[version - 1] * blockCount[version - 1];

// --- error correction: Reed-Solomon over the field with 256 elements ----------------

function multiply(a: number, b: number): number {
  let product = 0;
  for (let bit = 7; bit >= 0; bit--) {
    product = (product << 1) ^ ((product >> 7) * 0x11d) ^ (((b >> bit) & 1) * a);
  }
  return product;
}

/** The codewords that a reader needs to repair data. */
export function correction(data: number[], length: number): number[] {
  const generator: number[] = [...Array<number>(length - 1).fill(0), 1]; // without the first coefficient, which is 1
  for (let i = 0, root = 1; i < length; i++, root = multiply(root, 2)) {
    for (let j = 0; j < length; j++) {
      generator[j] = multiply(generator[j], root) ^ (generator[j + 1] ?? 0);
    }
  }
  const rest = Array<number>(length).fill(0);
  for (const byte of data) {
    const factor = byte ^ rest.shift()!;
    rest.push(0);
    generator.forEach((g, i) => (rest[i] ^= multiply(g, factor)));
  }
  return rest;
}

/** The text as codewords, blocks of them mixed, each with its correction. */
function encode(text: Uint8Array, version: number): number[] {
  const capacity = 8 * dataCodewords(version);
  const bits: number[] = [];
  const put = (value: number, length: number) => {
    for (let i = length - 1; i >= 0; i--) {
      bits.push((value >> i) & 1);
    }
  };
  put(0b0100, 4); // bytes
  put(text.length, version < 10 ? 8 : 16);
  text.forEach((byte) => put(byte, 8));
  put(0, Math.min(4, capacity - bits.length));
  put(0, -bits.length & 7);
  for (let pad = 0xec; bits.length < capacity; pad ^= 0xec ^ 0x11) {
    put(pad, 8);
  }
  const data = Array.from({ length: bits.length / 8 }, (_, i) => bits.slice(8 * i, 8 * i + 8).reduce((byte, bit) => byte * 2 + bit, 0));

  const count = blockCount[version - 1];
  const longer = data.length % count; // the last blocks have one more
  const blocks = Array.from({ length: count }, (_, i) => {
    const length = Math.floor(data.length / count);
    const start = i * length + Math.max(0, i - (count - longer));
    return data.slice(start, start + length + (i >= count - longer ? 1 : 0));
  });
  const mix = (parts: number[][]) => Array.from({ length: Math.max(...parts.map((p) => p.length)) }, (_, i) => parts.filter((p) => i < p.length).map((p) => p[i])).flat();
  return [...mix(blocks), ...mix(blocks.map((b) => correction(b, perBlock[version - 1])))];
}

// --- the picture ----------------------------------------------------------------------

/** A number with its remainder behind it, so that a reader can repair it. */
function withRemainder(value: number, generator: number, length: number): number {
  let rest = value << length;
  for (let bit = 31 - Math.clz32(rest); bit >= length; bit = 31 - Math.clz32(rest)) {
    rest ^= generator << (bit - length);
  }
  return (value << length) | rest;
}

/** What a code says about itself: level M, and which mask it has. */
export const formatBits = (mask: number) => withRemainder(mask, 0b10100110111, 10) ^ 0b101010000010010;
export const versionBits = (version: number) => withRemainder(version, 0b1111100100101, 12);

/** Patterns that keep a code from having large areas of one colour. x is the column. */
export const masks: ((x: number, y: number) => boolean)[] = [
  (x, y) => (x + y) % 2 === 0,
  (_, y) => y % 2 === 0,
  (x) => x % 3 === 0,
  (x, y) => (x + y) % 3 === 0,
  (x, y) => (Math.floor(x / 3) + Math.floor(y / 2)) % 2 === 0,
  (x, y) => ((x * y) % 2) + ((x * y) % 3) === 0,
  (x, y) => (((x * y) % 2) + ((x * y) % 3)) % 2 === 0,
  (x, y) => (((x + y) % 2) + ((x * y) % 3)) % 2 === 0,
];

/** The patterns that are the same for all codes of a version. What is undefined is for the data. */
function patterns(version: number): (boolean | undefined)[][] {
  const size = sizeOf(version);
  const grid = Array.from({ length: size }, () => Array<boolean | undefined>(size).fill(undefined));
  for (let i = 0; i < size; i++) {
    grid[6][i] = grid[i][6] = i % 2 === 0;
  }
  const centres = alignment(version);
  for (const y of centres) {
    for (const x of centres) {
      const inCorner = (x === 6 && y === 6) || (x === 6 && y === size - 7) || (x === size - 7 && y === 6);
      for (let i = 0; i < 25 && !inCorner; i++) {
        const [dx, dy] = [(i % 5) - 2, Math.floor(i / 5) - 2];
        grid[y + dy][x + dx] = Math.max(Math.abs(dx), Math.abs(dy)) !== 1;
      }
    }
  }
  for (const [cx, cy] of [[3, 3], [size - 4, 3], [3, size - 4]]) {
    for (let dy = -4; dy <= 4; dy++) {
      for (let dx = -4; dx <= 4; dx++) {
        if (grid[cy + dy]?.[cx + dx] !== undefined || (cy + dy >= 0 && cy + dy < size && cx + dx >= 0 && cx + dx < size)) {
          const ring = Math.max(Math.abs(dx), Math.abs(dy));
          grid[cy + dy][cx + dx] = ring !== 2 && ring !== 4;
        }
      }
    }
  }
  return grid;
}

/** Writes what a code says about itself, twice. */
function describe(grid: (boolean | undefined)[][], version: number, mask: number) {
  const size = grid.length;
  const format = formatBits(mask);
  for (let i = 0; i < 15; i++) {
    const bit = ((format >> i) & 1) === 1; // from the last one
    // Around the square at the top left, past the dotted lines.
    if (i < 8) {
      grid[i < 6 ? i : i + 1][8] = bit;
    } else {
      grid[8][i === 8 ? 7 : 14 - i] = bit;
    }
    // And shared by the other two.
    if (i < 8) {
      grid[8][size - 1 - i] = bit;
    } else {
      grid[size - 15 + i][8] = bit;
    }
  }
  grid[size - 8][8] = true;
  if (version >= 7) {
    const bits = versionBits(version);
    for (let i = 0; i < 18; i++) {
      const [far, near] = [size - 11 + (i % 3), Math.floor(i / 3)];
      grid[near][far] = grid[far][near] = ((bits >> i) & 1) === 1;
    }
  }
}

/** The free places in the order of the bits: up and down in pairs of columns, from the right. */
export function* places(grid: (boolean | undefined)[][]): Generator<[x: number, y: number]> {
  const size = grid.length;
  let up = true;
  for (let right = size - 1; right > 0; right -= 2, up = !up) {
    if (right === 6) {
      right--; // the dotted line
    }
    for (let i = 0; i < size; i++) {
      const y = up ? size - 1 - i : i;
      for (const x of [right, right - 1]) {
        if (grid[y][x] === undefined) {
          yield [x, y];
        }
      }
    }
  }
}

/** The grid of a version with everything that is not data. */
export function frame(version: number, mask: number): (boolean | undefined)[][] {
  const grid = patterns(version);
  describe(grid, version, mask);
  return grid;
}

/** How hard a code is to read. */
function penalty(grid: boolean[][]): number {
  const size = grid.length;
  let sum = 0;
  let dark = 0;
  const lookalike = /(?=(?:00001011101|10111010000))/g;
  for (const lines of [grid, grid[0].map((_, x) => grid.map((row) => row[x]))]) {
    for (const line of lines) {
      const text = line.map(Number).join("");
      for (const [run] of text.matchAll(/0{5,}|1{5,}/g)) {
        sum += run.length - 2;
      }
      sum += 40 * [...text.matchAll(lookalike)].length;
    }
  }
  grid.forEach((row, y) =>
    row.forEach((on, x) => {
      dark += Number(on);
      if (x > 0 && y > 0 && on === row[x - 1] && on === grid[y - 1][x] && on === grid[y - 1][x - 1]) {
        sum += 3;
      }
    }),
  );
  return sum + 10 * Math.floor(Math.abs((dark * 20) / size ** 2 - 10));
}

/** The modules of a QR code by rows, true for dark ones. It needs four light ones around it. */
export function qrCode(text: string): boolean[][] {
  const bytes = new TextEncoder().encode(text);
  let version = 1;
  while (4 + (version < 10 ? 8 : 16) + 8 * bytes.length > 8 * dataCodewords(version)) {
    if (++version > perBlock.length) {
      throw new Error("too long for a QR code");
    }
  }
  const words = encode(bytes, version);
  const codes = masks.map((masked, mask) => {
    const grid = frame(version, mask);
    let i = 0;
    for (const [x, y] of places(frame(version, mask))) {
      const bit = ((words[i >> 3] ?? 0) >> (7 - (i & 7))) & 1; // a few places can be left
      grid[y][x] = (bit === 1) !== masked(x, y);
      i++;
    }
    return grid as boolean[][];
  });
  const penalties = codes.map(penalty);
  return codes[penalties.indexOf(Math.min(...penalties))];
}
