// A long list in blocks, of which only those on the screen are loaded. The others keep their place, so that the list has
// its full length from the beginning, and the scroll bar stays where the mouse holds it.

import type { MessagePage, MessagePlaces } from "./api.ts";

export type Block = {
  /** The cursor that it begins below. The first one has none. That also is its name, whatever happens to the messages in it. */
  before: string;
  /** The time there. */
  at?: string;
  /** So many rows it should have. That counts until it is loaded. */
  size: number;
};

/** What a list begins with, and all that a search ever knows of what is further down. */
export const unknown: Block[] = [{ before: "", size: 0 }];

/** The blocks between the marks of the server. */
export const between = ({ total, every, marks }: MessagePlaces): Block[] =>
  [{ before: "", at: undefined }, ...marks].map(({ before, at }, i) => ({ before, at, size: i < marks.length ? every : total - i * every }));

/** What is loaded of a block: its page, and how many rows that makes. */
export type Loaded = { page: MessagePage; rows: number };
type Look = (before: string) => Loaded | undefined;

const sum = (blocks: Block[], look: Look) => blocks.reduce((n, b) => n + (look(b.before)?.rows ?? b.size), 0);

/**
 * Takes over new marks. The blocks that are in use stay, because with others, what is on the screen would have to be loaded
 * again. The marks after them can be new, which is where a first sync adds old messages.
 */
export function renew(blocks: Block[], places: MessagePlaces, used: ReadonlySet<string>, look: Look): Block[] {
  const last = blocks.findLastIndex((b) => used.has(b.before) && look(b.before));
  if (last < 0) {
    return between(places);
  }
  const next = blocks[last + 1] as Block | undefined;
  const kept = blocks.slice(0, next ? last + 2 : last + 1);
  const end = next ? next.at : look(blocks[last].before)!.page.messages.at(-1)?.receivedAt;
  const rest = between(places).slice(1).filter((b) => end !== undefined && b.at! < end);
  // The one in between has what is left.
  const open = kept[kept.length - 1];
  const others = [...kept.slice(0, -1), ...rest];
  return [...kept.slice(0, -1), { ...open, size: Math.max(0, places.total - sum(others, look)) }, ...rest];
}

/** If more belongs to a block than one page has, or if nobody knows what comes below it, another one begins there. */
export function split(blocks: Block[], look: Look): Block[] {
  let out = blocks;
  for (const [i, b] of blocks.entries()) {
    const found = look(b.before);
    const next = found?.page.nextCursor;
    if (next && blocks[i + 1]?.before !== next && !blocks.some((x) => x.before === next)) {
      const at = out.indexOf(b) + 1;
      out = [...out.slice(0, at), { before: next, at: found.page.messages.at(-1)?.receivedAt, size: Math.max(0, b.size - found.rows) }, ...out.slice(at)];
    }
  }
  return out;
}

/** Where each block begins, and all rows. Those that are not loaded are undefined. */
export function lay<Row>(blocks: Block[], rowsOf: (before: string) => Row[] | undefined): { rows: (Row | undefined)[]; starts: number[] } {
  const rows: (Row | undefined)[] = [];
  const starts: number[] = [];
  for (const b of blocks) {
    starts.push(rows.length);
    const own = rowsOf(b.before);
    if (own) {
      own.forEach((row) => rows.push(row));
    } else {
      for (let i = 0; i < b.size; i++) {
        rows.push(undefined);
      }
    }
  }
  return { rows, starts };
}

/** The blocks with something between two rows, also one without a size that begins there: nobody knows yet what is in it. */
export function blocksIn(blocks: Block[], starts: number[], length: number, from: number, to: number): string[] {
  const has = (start: number, end: number) => (start === end ? start >= from && start <= to : start <= to && end > from);
  return blocks.filter((_, i) => has(starts[i], starts[i + 1] ?? length)).map((b) => b.before);
}
