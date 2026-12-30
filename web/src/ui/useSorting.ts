import { useEffect, useLayoutEffect, useRef, useState, type PointerEvent as ReactPointerEvent } from "react";
import { ignoreClick } from "../holding.ts";
import { moved, placeOf } from "./sorting.ts";

/** What useSorting returns. */
export type Sorting = ReturnType<typeof useSorting>;

/** A click may shake this much. */
const threshold = 5;
/** So close to the edge, the page scrolls along, by up to so many pixels at a time. */
const margin = 64;
const fastest = 14;

/** What is being dragged, and where on it the pointer is. */
type Held = { id: number; grip: number; y: number };

/**
 * Lets a mouse, a pen or a finger put the entries of a list elsewhere, by a handle in each of them. The others make room at
 * once. Nothing is stored before it is let go, and Escape gives up. Dragging is never the only way: move is for a menu.
 */
export function useSorting(ids: number[], onSorted: (ids: number[]) => void) {
  const latest = useRef({ ids, onSorted });
  latest.current = { ids, onSorted };
  /** As it is while something is dragged. */
  const [order, setOrder] = useState<number[]>();
  const current = useRef<number[]>(undefined);
  const held = useRef<Held>(undefined);
  const items = useRef(new Map<number, HTMLElement>());
  const giveUp = useRef(() => {});
  useEffect(() => () => giveUp.current(), []);

  /** Puts the entry below the pointer, wherever the list has it now. */
  const follow = () => {
    const element = held.current && items.current.get(held.current.id);
    if (held.current && element) {
      element.style.transform = "";
      element.style.transform = `translateY(${held.current.y - held.current.grip - element.getBoundingClientRect().top}px)`;
    }
  };
  useLayoutEffect(follow, [order]);

  const grab = (id: number, e: ReactPointerEvent<HTMLElement>) => {
    const element = items.current.get(id);
    if (e.button !== 0 || e.ctrlKey || !e.isPrimary || !element) {
      return;
    }
    giveUp.current(); // of one that was never let go
    const { pointerId, clientY } = e;
    const grip = clientY - element.getBoundingClientRect().top;
    const scroller = scrollerOf(element);
    const life = new AbortController();
    const listen = { signal: life.signal, capture: true };
    let frame = 0;

    const arrange = () => {
      const { id, y } = held.current!;
      const others = current.current!.filter((o) => o !== id);
      const middles = others.map((o) => {
        const r = items.current.get(o)?.getBoundingClientRect();
        return r ? r.top + r.height / 2 : -Infinity;
      });
      const next = moved(current.current!, id, placeOf(y, middles));
      if (next.some((o, i) => o !== current.current![i])) {
        current.current = next;
        setOrder(next);
      } else {
        follow();
      }
    };
    const scrollAlong = () => {
      const box = scroller?.getBoundingClientRect();
      const y = held.current?.y;
      if (scroller && box && y !== undefined) {
        const depth = Math.min(0, y - box.top - margin) + Math.max(0, y - box.bottom + margin);
        const before = scroller.scrollTop;
        scroller.scrollTop += Math.sign(depth) * Math.ceil(Math.min(1, Math.abs(depth) / margin) * fastest);
        if (scroller.scrollTop !== before) {
          arrange();
        }
      }
      frame = requestAnimationFrame(scrollAlong);
    };
    const end = (drop: boolean) => {
      life.abort();
      cancelAnimationFrame(frame);
      giveUp.current = () => {};
      const next = current.current;
      if (!held.current || !next) {
        return;
      }
      const element = items.current.get(id);
      if (element) {
        element.style.transform = "";
      }
      held.current = undefined;
      current.current = undefined;
      setOrder(undefined);
      if (drop && next.some((o, i) => o !== latest.current.ids[i])) {
        latest.current.onSorted(next);
      }
    };
    giveUp.current = () => end(false);

    window.addEventListener("pointermove", (m) => {
      if (m.pointerId !== pointerId) {
        return;
      }
      if (m.buttons === 0) {
        end(false); // it was let go where nobody has noticed
        return;
      }
      if (!held.current) {
        if (Math.abs(m.clientY - clientY) < threshold) {
          return;
        }
        held.current = { id, grip, y: m.clientY };
        current.current = latest.current.ids;
        setOrder(latest.current.ids);
        ignoreClick();
        frame = requestAnimationFrame(scrollAlong);
      }
      held.current.y = m.clientY;
      arrange();
    }, listen);
    window.addEventListener("pointerup", (u) => u.pointerId === pointerId && end(true), listen);
    window.addEventListener("pointercancel", (c) => c.pointerId === pointerId && end(false), listen);
    window.addEventListener("blur", (b) => b.target === window && end(false), listen);
    window.addEventListener("keydown", (k) => {
      if (k.key === "Escape" && held.current) {
        k.preventDefault();
        k.stopPropagation();
        end(false);
      }
    }, listen);
  };

  return {
    /** The ids as they are to be shown. */
    order: order ?? ids,
    /** One place up (-1) or down (1). */
    move: (id: number, by: 1 | -1) => onSorted(moved(ids, id, ids.indexOf(id) + by)),
    /** For the element of an entry. */
    item: (id: number) => ({
      ref: (element: HTMLElement | null) => {
        if (element) {
          items.current.set(id, element);
        } else {
          items.current.delete(id);
        }
      },
      "data-held": (order && held.current?.id === id) || undefined,
    }),
    /** For the button in it. It has to have touch-none, or a finger scrolls. */
    handle: (id: number) => ({ onPointerDown: (e: ReactPointerEvent<HTMLElement>) => grab(id, e) }),
  };
}

function scrollerOf(element: HTMLElement): HTMLElement | null {
  let around = element.parentElement;
  while (around && !/auto|scroll/.test(getComputedStyle(around).overflowY)) {
    around = around.parentElement;
  }
  return around;
}
