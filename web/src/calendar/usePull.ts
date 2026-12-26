import { useEffect, useRef, useState, type PointerEvent as ReactPointerEvent, type RefObject } from "react";
import type { ViewProps } from "./CalendarPage";
import type { Entry } from "./layout.ts";
import { canMove, isStill, pullOf, type Pull, type Spot } from "./move.ts";

/** A click may shake this much. */
const threshold = 5;
/** So close to the edge, the page scrolls along, by up to so many pixels at a time. */
const margin = 32;
const fastest = 14;

type Options = Pick<ViewProps, "onPull" | "onDrop"> & {
  scroller: RefObject<HTMLElement | null>;
  /** The place under the pointer, also if that is next to the view. */
  spot: (x: number, y: number) => Spot;
  /** From where to where the view scrolls along, if it helps this event. */
  area: (entry: Entry) => [top: number, bottom: number] | undefined;
};

/** Lets a mouse or a pen move events. A finger scrolls and swipes. */
export function usePull(options: Options) {
  const latest = useRef(options);
  latest.current = options;
  const [className, setClassName] = useState("");
  const giveUp = useRef(() => {});
  useEffect(() => () => giveUp.current(), []);

  const grab = (entry: Entry, e: ReactPointerEvent) => {
    if (e.button !== 0 || e.ctrlKey || !e.isPrimary || e.pointerType === "touch" || !latest.current.onPull) {
      return;
    }
    const { pointerId, clientX, clientY } = e;
    const edge = (e.target as Element).closest("[data-edge]") ? "end" : "move";
    const from = latest.current.spot(clientX, clientY);
    const movable = canMove(entry);
    const life = new AbortController();
    const listen = { signal: life.signal, capture: true };
    let [x, y] = [clientX, clientY];
    let pull: Pull | undefined; // since it has begun
    let frame = 0;

    const follow = () => {
      if (movable) {
        const next = pullOf(entry, edge, from, latest.current.spot(x, y));
        if (next.days !== pull?.days || next.minutes !== pull.minutes) {
          pull = next;
          latest.current.onPull?.(entry, next);
        }
      }
    };
    const scrollAlong = () => {
      const element = latest.current.scroller.current;
      const [top, bottom] = latest.current.area(entry) ?? [];
      if (element && top !== undefined && bottom !== undefined) {
        // Only towards the edge: many events are close to it when they are grabbed.
        const depth = y < clientY ? Math.min(0, y - top - margin) : Math.max(0, y - bottom + margin);
        const before = element.scrollTop;
        element.scrollTop += Math.sign(depth) * Math.ceil(Math.min(1, Math.abs(depth) / margin) * fastest);
        if (element.scrollTop !== before) {
          follow();
        }
      }
      frame = requestAnimationFrame(scrollAlong);
    };
    const begin = () => {
      // Also outside of the window. The event itself may be drawn anew somewhere else.
      latest.current.scroller.current?.setPointerCapture(pointerId);
      setClassName(`select-none ${!movable ? "cursor-not-allowed" : edge === "end" ? "cursor-ns-resize" : "cursor-grabbing"}`);
      ignoreClick();
      if (movable) {
        frame = requestAnimationFrame(scrollAlong);
      }
    };
    let begun = false;
    const end = (drop: boolean) => {
      life.abort();
      cancelAnimationFrame(frame);
      giveUp.current = () => {};
      if (!begun) {
        return;
      }
      setClassName("");
      if (drop && pull && !isStill(pull)) {
        latest.current.onDrop?.(entry, pull);
      } else {
        latest.current.onPull?.(entry);
      }
    };
    giveUp.current(); // of one that was never let go
    giveUp.current = () => end(false);

    window.addEventListener("pointermove", (m) => {
      if (m.pointerId !== pointerId) {
        return;
      }
      if (m.buttons === 0) {
        end(false); // it was let go where nobody has noticed
        return;
      }
      [x, y] = [m.clientX, m.clientY];
      if (!begun && Math.hypot(x - clientX, y - clientY) >= threshold) {
        begun = true;
        begin();
      }
      if (begun) {
        follow();
      }
    }, listen);
    window.addEventListener("pointerup", (u) => {
      if (u.pointerId === pointerId) {
        [x, y] = [u.clientX, u.clientY];
        if (begun) {
          follow();
        }
        end(true);
      }
    }, listen);
    window.addEventListener("pointercancel", (c) => c.pointerId === pointerId && end(false), listen);
    window.addEventListener("blur", (b) => b.target === window && end(false), listen);
    window.addEventListener("keydown", (k) => {
      if (k.key === "Escape" && begun) {
        k.preventDefault();
        k.stopPropagation(); // it would close the event that is open
        end(false);
      }
    }, listen);
  };
  return { grab, className };
}

/** Letting go is not a click, neither on the event nor on a free time. */
function ignoreClick() {
  const life = new AbortController();
  const listen = { signal: life.signal, capture: true };
  window.addEventListener("click", (e) => {
    e.preventDefault();
    e.stopPropagation();
  }, listen);
  // The click comes right after the pointer has gone up.
  window.addEventListener("pointerup", () => setTimeout(() => life.abort()), listen);
  window.addEventListener("pointerdown", () => life.abort(), listen);
}
