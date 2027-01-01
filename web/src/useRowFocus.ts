import { useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent, type RefObject } from "react";
import type { Virtualizer } from "@tanstack/react-virtual";
import { step } from "./ui/focus.ts";

type Options = {
  virtualizer: Virtualizer<HTMLDivElement, Element>;
  scroller: RefObject<HTMLDivElement | null>;
  /** What the rows are: each has its id in data-message or data-contact. */
  kind: "message" | "contact";
  /** The ids of all rows, also of those that are not drawn. Those that are not loaded have none. */
  ids: (number | undefined)[];
  /** The row of what is open. */
  open?: number;
  /** Something is open, which may not be in the list. */
  isOpen: boolean;
  /** It is the form for writing, which was opened from that row. */
  writing?: boolean;
  /** What is open takes the place of the list. */
  hidden: boolean;
};

/** The id of the row that has the focus. */
export function focusedRow(kind: Options["kind"]): number | undefined {
  const row = document.activeElement?.closest<HTMLElement>(`[data-${kind}]`);
  return row ? Number(row.dataset[kind]) : undefined;
}

/**
 * The keyboard in a list that draws only the rows on screen: Tab leads to one row, and the
 * arrow keys to the others. The one with the focus may be out of sight, and then nothing
 * is left of it but its number.
 */
export function useRowFocus({ virtualizer, scroller, kind, ids, open, isOpen, writing = false, hidden }: Options) {
  const rows = virtualizer.getVirtualItems();
  const [focused, setFocused] = useState<number>();
  const inSight = (id: number | undefined) => (id === undefined ? undefined : rows.find((r) => ids[r.index] === id)?.index);
  const scrolled = virtualizer.scrollOffset ?? 0;
  const tabStop = inSight(focused) ?? inSight(open) ?? rows.find((r) => r.start >= scrolled && ids[r.index] !== undefined)?.index ?? rows[0]?.index;

  // A hidden list is at its top, says the browser, and brings the place back later without
  // saying so. If someone has scrolled right before, the rows on screen would be missing.
  useLayoutEffect(() => {
    if (!hidden) {
      // Not right now: the virtualizer draws at once, which React does not allow here.
      queueMicrotask(() => scroller.current?.dispatchEvent(new Event("scroll")));
    }
  }, [hidden]);

  const wanted = useRef<number>(undefined);
  /** A row that a key leads to, and that is not loaded yet. */
  const wantedAt = useRef<number>(undefined);
  // Whoever closes something goes on where it is in the list.
  const lastOpen = useRef(open);
  useEffect(() => {
    if (isOpen) {
      lastOpen.current = open;
    } else if (lastOpen.current !== undefined) {
      if (!document.activeElement || document.activeElement === document.body) {
        wanted.current = lastOpen.current;
        setFocused(lastOpen.current);
      }
      lastOpen.current = undefined;
    }
  }, [isOpen, open]);
  // After writing, the message is open again, and the focus is on its row. Without one, it is on
  // the list, where no key changes anything yet.
  const wrote = useRef(writing);
  useEffect(() => {
    if (wrote.current && !writing && !hidden && (!document.activeElement || document.activeElement === document.body)) {
      if (isOpen && open !== undefined) {
        wanted.current = open;
        setFocused(open);
      } else {
        scroller.current?.closest<HTMLElement>("[data-list]")?.focus({ preventScroll: true });
      }
    }
    wrote.current = writing;
  }, [writing, isOpen, open, hidden]);
  useEffect(() => {
    const id = wantedAt.current !== undefined ? ids[wantedAt.current] : undefined;
    if (id !== undefined) {
      wantedAt.current = undefined;
      wanted.current = id;
      setFocused(id);
    }
    const row = wanted.current !== undefined && scroller.current?.querySelector<HTMLElement>(`[data-${kind}="${wanted.current}"] button`);
    if (row) {
      wanted.current = undefined;
      row.focus({ preventScroll: true });
    }
  });

  function onKeyDown(e: KeyboardEvent) {
    const at = ids.indexOf(focusedRow(kind) ?? -1);
    const next = e.altKey || e.ctrlKey || e.metaKey || !["ArrowDown", "ArrowUp", "Home", "End"].includes(e.key) ? undefined : step(e.key, at, ids.length);
    if (next !== undefined && at >= 0) {
      e.preventDefault();
      const around = (e.key === "ArrowDown" && next < at) || (e.key === "ArrowUp" && next > at);
      if (!around) {
        wanted.current = ids[next];
        wantedAt.current = ids[next] === undefined ? next : undefined;
        setFocused(ids[next]);
        virtualizer.scrollToIndex(next);
      }
    }
  }
  return { tabStop, onKeyDown, onFocus: setFocused };
}
