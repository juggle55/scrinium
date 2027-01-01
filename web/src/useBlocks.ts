import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useQueries, useQuery, useQueryClient, type keepPreviousData } from "@tanstack/react-query";
import type { MessagePage } from "./api";
import { announced } from "./queries";
import { between, blocksIn, lay, renew, split, unknown, type Block, type Loaded } from "./blocks.ts";

export type Part = { before: string; until?: string; limit: number; places?: number };

/** So many rows are in a block. */
const every = 100;
/** The most that the server gives at once, for a block that has grown. */
const most = 200;
/** A block is loaded so many rows before it comes into view. */
const ahead = 20;
/** In milliseconds. Whoever pulls the scroll bar past a block does not need it, so it is only loaded once the list rests for so long. */
const rest = 120;
/** With the wheel or a key, the list moves by fewer rows at once, and nobody should see it wait. */
const step = 40;
/** The marks of a long list take the server a moment, so not each change asks for them. */
const long = 5000;
const oftenEnough = 30_000;

type Options<Row> = {
  queryKey: readonly unknown[];
  load: (part: Part, signal: AbortSignal) => Promise<MessagePage>;
  enabled: boolean;
  placeholder?: typeof keepPreviousData;
  /** Makes rows of the messages of all blocks that are loaded, in their order. */
  toRows: (pages: { before: string; page: MessagePage }[]) => Map<string, Row[]>;
};

type State = {
  list: string;
  blocks: Block[];
  /** Those that were on the screen. What was loaded of them stays. */
  used: ReadonlySet<string>;
  /** Those on the screen, and next to it. Only they are loaded again when something changes. */
  near: ReadonlySet<string>;
  /** The marks that blocks was made from. */
  places?: MessagePage["places"];
};

const same = (a: ReadonlySet<string>, b: ReadonlySet<string>) => a.size === b.size && [...a].every((x) => b.has(x));

/** The rows of a long list, of which only those near the screen are loaded. See blocks.ts. */
export function useBlocks<Row>({ queryKey, load, enabled, placeholder, toRows }: Options<Row>) {
  const client = useQueryClient();
  const list = JSON.stringify(queryKey);
  const begin: State = { list, blocks: unknown, used: new Set([""]), near: new Set([""]) };
  const [stored, setState] = useState(begin);
  const state = stored.list === list ? stored : begin;
  const update = (change: (old: State) => Partial<State>) => setState((old) => (old.list === list ? { ...old, ...change(old) } : { ...begin, ...change(begin) }));
  const latest = useRef(state);
  latest.current = state;
  const asked = useRef<{ list: string; at: number; places: NonNullable<MessagePage["places"]> }>(undefined);

  const options = (before: string) => ({
    queryKey: [...queryKey, before],
    queryFn: async ({ signal }: { signal: AbortSignal }) => {
      const { blocks } = latest.current;
      const until = blocks[blocks.findIndex((b) => b.before === before) + 1]?.before;
      const known = asked.current?.list === list ? asked.current : undefined;
      const now = Date.now();
      const places = before === "" && (!known || known.places.total < long || now - known.at > oftenEnough);
      const old = client.getQueryData<MessagePage>([...queryKey, before]);
      const page = await load({ before, until, limit: until ? most : every, ...(places && { places: every }) }, signal);
      if (before !== "" && known && old && old.messages.length !== page.messages.length) {
        known.at = 0; // the marks are from before that
      }
      if (page.places) {
        asked.current = { list, at: now, places: page.places };
      }
      // Those from before are still good. Without them, a list that is loaded again before it was drawn would never have any.
      return before === "" && !page.places && known ? { ...page, places: known.places } : page;
    },
  });
  const first = useQuery({ ...announced, ...options(""), enabled, placeholderData: placeholder });
  const further = state.blocks.filter((b) => b.before !== "" && state.used.has(b.before)).map((b) => b.before);
  const others = useQueries({
    queries: further.map((before) => ({
      ...options(before),
      enabled: enabled && state.near.has(before),
      ...announced, // coming back to it is no reason to load it again, only a change is
    })),
  });

  const pages = enabled ? [{ before: "", page: first.data }, ...further.map((before, i) => ({ before, page: others[i].data }))].filter((p): p is { before: string; page: MessagePage } => !!p.page) : [];
  const data = useSame(pages.flatMap((p) => [p.before, p.page]));
  const rowsOf = useMemo(() => toRows(pages), [data, toRows]);

  // What was loaded can say more about what is there. This comes to an end, because it says it once.
  const look = (before: string): Loaded | undefined => {
    const page = pages.find((p) => p.before === before)?.page;
    return page && { page, rows: rowsOf.get(before)?.length ?? 0 };
  };
  let { blocks } = state;
  const places = first.isPlaceholderData ? undefined : first.data?.places;
  if (places && places !== state.places) {
    blocks = state.places ? renew(blocks, places, state.used, look) : between(places);
  }
  if (!first.isPlaceholderData) {
    blocks = split(blocks, look); // what still shows of another list says nothing about this one
  }
  if (blocks !== state.blocks) {
    setState({ ...state, blocks, places: places ?? state.places });
  }

  const { rows, starts } = useMemo(() => lay(blocks, (before) => rowsOf.get(before)), [blocks, rowsOf]);

  /** Loads what is between two rows, and forgets nothing of the others. */
  const timer = useRef<number>(undefined);
  const shownFrom = useRef(0);
  const show = useCallback(
    (names: string[]) => {
      const { near, used } = latest.current;
      const next = new Set(["", ...names]);
      if (!same(next, near) || names.some((n) => !used.has(n))) {
        update((old) => ({ near: next, used: new Set([...old.used, ...names]) }));
      }
    },
    [list],
  );
  const near = (from: number, to: number) => blocksIn(blocks, starts, rows.length, from - ahead, to + ahead);
  /** Has to be called with the rows on the screen, whenever they change. */
  const useShown = (from: number, to: number) => {
    const names = near(from, to);
    const key = names.join();
    // Where it was with the last picture, also if that needed no other blocks.
    useEffect(() => {
      const timer = window.setTimeout(() => (shownFrom.current = from), 0);
      return () => window.clearTimeout(timer);
    }, [from]);
    useEffect(() => {
      const { blocks, used } = latest.current;
      const next = (n: string) => blocks.some((b, i) => used.has(b.before) && (blocks[i - 1]?.before === n || blocks[i + 1]?.before === n));
      window.clearTimeout(timer.current);
      const slow = Math.abs(from - shownFrom.current) <= step;
      shownFrom.current = from;
      if (slow && names.every((n) => used.has(n) || next(n))) {
        show(names);
      } else {
        timer.current = window.setTimeout(() => show(names), rest);
      }
      return () => window.clearTimeout(timer.current);
    }, [key, show]);
  };
  /** Loads everything between two rows. They are there with one of the next pictures. */
  const fill = async (from: number, to: number) => {
    const names = blocksIn(blocks, starts, rows.length, from, to);
    await Promise.all(names.map((n) => client.ensureQueryData(options(n))));
    update((old) => ({ used: new Set([...old.used, ...names]) }));
  };

  const failed = others.filter((q) => q.isError && !q.isFetching);
  return {
    first,
    rows,
    useShown,
    fill,
    /** The time at a row that is not loaded, roughly. */
    timeAt: (index: number) => blocks[starts.findLastIndex((s) => s <= index)]?.at,
    /** More may be there than the rows say, because only a search in all of it could tell. */
    open: !first.data?.places && !state.places && blocks.some((b) => !rowsOf.has(b.before)),
    failed: failed.length > 0,
    retry: () => failed.forEach((q) => void q.refetch()),
  };
}

/** The same array as long as what is in it is the same. */
function useSame<T>(list: T[]): T[] {
  const last = useRef(list);
  if (last.current.length !== list.length || last.current.some((x, i) => x !== list[i])) {
    last.current = list;
  }
  return last.current;
}
