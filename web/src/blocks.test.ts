import test from "node:test";
import assert from "node:assert/strict";
import type { Message, MessagePage, MessagePlaces } from "./api.ts";
import { between, blocksIn, lay, renew, split, unknown, type Block, type Loaded } from "./blocks.ts";

/** Message n is the nth from the top of 1000. The later ones are older. */
const time = (n: number) => `2026-01-01T00:00:00Z ${String(9999 - n)}`;
const cursor = (n: number) => `c${n}`;
const places = (total: number, every = 100): MessagePlaces => ({ total, every, marks: Array.from({ length: Math.ceil(total / every) - 1 }, (_, i) => ({ before: cursor((i + 1) * every), at: time((i + 1) * every) })) });
const page = (from: number, to: number, more = false): Loaded => ({
  page: { messages: Array.from({ length: to - from }, (_, i) => ({ id: from + i + 1, receivedAt: time(from + i + 1) }) as Message), nextCursor: more ? cursor(to) : "" } satisfies MessagePage,
  rows: to - from,
});
const show = (blocks: Block[]) => blocks.map((b) => `${b.before || "top"}:${b.size}`).join(" ");
const looking = (pages: Record<string, Loaded>) => (before: string) => pages[before] as Loaded | undefined;

test("the marks of the server make a list of its full length", () => {
  assert.equal(show(between(places(250))), "top:100 c100:100 c200:50");
  assert.equal(show(between(places(200))), "top:100 c100:100");
  assert.equal(show(between(places(30))), "top:30");
  assert.equal(show(between(places(0))), "top:0");
});

test("a search only knows that there is more", () => {
  const look = looking({ "": page(0, 100, true) });
  const two = split(unknown, look);
  assert.equal(show(two), "top:0 c100:0");
  assert.equal(split(two, look), two); // once
  const end = looking({ "": page(0, 100, true), c100: page(100, 130) });
  assert.equal(show(split(two, end)), "top:0 c100:0");
});

test("a block that has got more than a page is divided", () => {
  const blocks = between(places(300));
  const look = looking({ "": { ...page(0, 200, true), page: { ...page(0, 200).page, nextCursor: "new" } } });
  assert.equal(show(split(blocks, look)), "top:100 new:0 c100:100 c200:100");
});

test("new marks leave what is in use alone", () => {
  const blocks = between(places(500));
  const look = looking({ "": page(0, 100), c100: page(100, 200) });
  // Three new messages at the top, which are not loaded yet, move all marks.
  const moved = places(503);
  moved.marks = moved.marks.map((_, i) => ({ before: `n${i}`, at: time((i + 1) * 100 - 3) }));
  const now = renew(blocks, moved, new Set(["", "c100"]), look);
  assert.deepEqual(now.slice(0, 3).map((b) => b.before), ["", "c100", "c200"]);
  assert.equal(now.reduce((n, b) => n + (look(b.before)?.rows ?? b.size), 0), 503);
  assert.ok(now.every((b, i) => i < 2 || now[i - 1].at! > b.at!), "in order");
  assert.equal(show(renew(blocks, places(700), new Set(), look)), show(between(places(700))));
});

test("a first sync adds old messages at the end", () => {
  const blocks = between(places(150));
  const look = looking({ "": page(0, 100), c100: page(100, 150) });
  const now = renew(blocks, places(1000), new Set(["", "c100"]), look);
  assert.equal(show(now.slice(0, 4)), "top:100 c100:100 c200:100 c300:100");
  assert.equal(now.length, 10);
});

test("where the rows are", () => {
  const blocks = between(places(250));
  const { rows, starts } = lay(blocks, (before) => (before === "c100" ? Array.from({ length: 98 }, (_, i) => i) : undefined));
  assert.deepEqual([rows.length, ...starts], [248, 0, 100, 198]);
  assert.deepEqual([rows[99], rows[100], rows[197], rows[198]], [undefined, 0, 97, undefined]);
  assert.deepEqual(blocksIn(blocks, starts, 248, 0, 50), [""]);
  assert.deepEqual(blocksIn(blocks, starts, 248, 90, 110), ["", "c100"]);
  assert.deepEqual(blocksIn(blocks, starts, 248, 100, 197), ["c100"]);
  assert.deepEqual(blocksIn(blocks, starts, 248, 240, 247), ["c200"]);
  // One without a size is there where it begins.
  assert.deepEqual(blocksIn([...unknown, { before: "x", size: 0 }], [0, 100], 100, 60, 120), ["", "x"]);
  assert.deepEqual(blocksIn(unknown, [0], 0, 0, 0), [""]);
});
