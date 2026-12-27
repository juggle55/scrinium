import { useEffect, useRef, useState, type PointerEvent as ReactPointerEvent, type RefObject } from "react";
import type { ViewProps } from "./CalendarPage";
import type { Entry } from "./layout.ts";
import { canMove, isStill, pullOf, type Pull, type Spot } from "./move.ts";

/** What usePull does with a pointer from when it goes down. */
type Grasp = {
  finger: boolean;
  /** What the pointer looks like. */
  cursor: string;
  /** Without it, only the cursor changes. */
  follow?: (at: Spot) => void;
  /** From where to where the view scrolls along. */
  area: () => [top: number, bottom: number] | undefined;
  /** It was let go, or given up. left says whether the pointer has moved. */
  end: (drop: boolean, left: boolean) => void;
};

/** A click may shake this much. */
const threshold = 5;
/** A finger scrolls and swipes. It moves an event after it has stayed on it for so many milliseconds, and shakes more. */
const hold = 400;
const shaking = 10;
/** So close to the edge, the page scrolls along, by up to so many pixels at a time. A finger covers more of it. */
const margin = 32;
const fingerMargin = 56;
const fastest = 14;

type Options = Pick<ViewProps, "onPull" | "onDrop" | "onOpen" | "onDraw" | "onDrawn"> & {
  scroller: RefObject<HTMLElement | null>;
  /** The place under the pointer, also if that is next to the view. */
  spot: (x: number, y: number) => Spot;
  /** From where to where the view scrolls along, if it helps this event, or a new one. */
  area: (entry?: Entry) => [top: number, bottom: number] | undefined;
};

/** Lets a mouse or a pen move events and pull new ones over free time, and a finger that is held there. */
export function usePull(options: Options) {
  const latest = useRef(options);
  latest.current = options;
  const [className, setClassName] = useState("");
  const giveUp = useRef(() => {});
  useEffect(() => () => giveUp.current(), []);
  useEffect(() => {
    // Browsers only wait for an answer to touches, and can be kept from scrolling, where such a listener is from the start.
    const life = new AbortController();
    latest.current.scroller.current?.addEventListener("touchmove", () => {}, { passive: false, signal: life.signal });
    return () => life.abort();
  }, []);

  const grab = (entry: Entry, e: ReactPointerEvent) => {
    if (e.button !== 0 || e.ctrlKey || !e.isPrimary || !latest.current.onPull) {
      return;
    }
    const finger = e.pointerType === "touch";
    // The lower edge is too small for a finger.
    const edge = !finger && (e.target as Element).closest("[data-edge]") ? "end" : "move";
    const from = latest.current.spot(e.clientX, e.clientY);
    const movable = canMove(entry);
    if (finger && !movable) {
      return; // there is no cursor to say so
    }
    let pull: Pull | undefined; // since it has begun
    begin(e, {
      finger,
      cursor: !movable ? "cursor-not-allowed" : edge === "end" ? "cursor-ns-resize" : "cursor-grabbing",
      area: () => latest.current.area(entry),
      follow: movable
        ? (at) => {
            const next = pullOf(entry, edge, from, at);
            if (next.days !== pull?.days || next.minutes !== pull.minutes) {
              pull = next;
              latest.current.onPull?.(entry, next, finger);
            }
          }
        : undefined,
      end: (drop, left) => {
        if (drop && pull && !isStill(pull)) {
          latest.current.onDrop?.(entry, pull);
        } else {
          latest.current.onPull?.(entry);
          if (drop && finger && !left) {
            latest.current.onOpen(entry); // it was only a slow tap
          }
        }
      },
    });
  };

  /** Pulls a new event, from a pointer that goes down on free time. */
  const draw = (e: ReactPointerEvent) => {
    if (e.target !== e.currentTarget || e.button !== 0 || e.ctrlKey || !e.isPrimary || !latest.current.onDraw) {
      return;
    }
    const finger = e.pointerType === "touch";
    const from = latest.current.spot(e.clientX, e.clientY);
    let to: Spot | undefined; // as long as a finger only stays, it is an event of the usual length
    begin(e, {
      finger,
      cursor: "cursor-crosshair",
      area: () => latest.current.area(),
      follow: (at) => {
        const near = Math.abs(at.minutes - from.minutes) < 10 && at.day === from.day;
        to = finger && !to && near ? undefined : at;
        latest.current.onDraw?.(from, to, finger);
      },
      end: (drop) => {
        latest.current.onDraw?.();
        if (drop) {
          latest.current.onDrawn?.(from, to);
        }
      },
    });
  };

  const begin = (e: ReactPointerEvent, { finger, cursor, follow: go, area, end: finish }: Grasp) => {
    const { pointerId, clientX, clientY } = e;
    const life = new AbortController();
    const listen = { signal: life.signal, capture: true };
    let [x, y] = [clientX, clientY];
    let frame = 0;
    const follow = () => go?.(latest.current.spot(x, y));
    const close = finger ? fingerMargin : margin;
    const scrollAlong = () => {
      const element = latest.current.scroller.current;
      const [top, bottom] = area() ?? [];
      if (element && top !== undefined && bottom !== undefined) {
        // Only towards the edge: many events are close to it when they are grabbed.
        const depth = y < clientY ? Math.min(0, y - top - close) : Math.max(0, y - bottom + close);
        const before = element.scrollTop;
        element.scrollTop += Math.sign(depth) * Math.ceil(Math.min(1, Math.abs(depth) / close) * fastest);
        if (element.scrollTop !== before) {
          follow();
        }
      }
      frame = requestAnimationFrame(scrollAlong);
    };
    const start = () => {
      // Also outside of the window. The event itself may be drawn anew somewhere else.
      latest.current.scroller.current?.setPointerCapture(pointerId);
      setClassName(`select-none ${cursor}`);
      if (!finger) {
        ignoreClick();
      }
      if (go) {
        frame = requestAnimationFrame(scrollAlong);
      }
    };
    let begun = false;
    let left = false; // the place where it was grabbed
    let timer = 0;
    const end = (drop: boolean) => {
      life.abort();
      clearTimeout(timer);
      cancelAnimationFrame(frame);
      giveUp.current = () => {};
      if (!begun) {
        return;
      }
      setClassName("");
      finish(drop, left);
    };
    giveUp.current(); // of one that was never let go
    giveUp.current = () => end(false);
    if (finger) {
      holdTouch(e.target as Element, () => begun);
      timer = window.setTimeout(() => {
        begun = true;
        start();
        follow();
        navigator.vibrate?.(10); // not on iPhones
      }, hold);
      // The second finger wants something else, such as to zoom.
      window.addEventListener("pointerdown", () => end(false), listen);
      window.addEventListener("contextmenu", (c) => c.preventDefault(), listen);
    }

    window.addEventListener("pointermove", (m) => {
      if (m.pointerId !== pointerId) {
        return;
      }
      if (m.buttons === 0) {
        end(false); // it was let go where nobody has noticed
        return;
      }
      [x, y] = [m.clientX, m.clientY];
      if (Math.hypot(x - clientX, y - clientY) >= (finger ? shaking : threshold)) {
        left = true;
        if (!begun && finger) {
          end(false); // it scrolls or swipes
          return;
        }
        if (!begun) {
          begun = true;
          start();
        }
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
  return { grab, draw, className };
}

/**
 * Keeps a finger from scrolling, swiping and clicking from when it holds something until it is gone. All of a touch goes to
 * the element where it began, even when that is no longer on the page because the event is drawn in another day.
 */
function holdTouch(target: Element, holds: () => boolean) {
  const life = new AbortController();
  const keep = (e: Event) => {
    if (holds()) {
      if (e.cancelable) {
        e.preventDefault();
      }
      e.stopPropagation();
    }
  };
  const over = (e: Event) => (e as TouchEvent).targetTouches.length === 0 && life.abort();
  target.addEventListener("touchmove", keep, { passive: false, signal: life.signal });
  target.addEventListener("touchend", (e) => {
    keep(e);
    over(e);
  }, { passive: false, signal: life.signal });
  target.addEventListener("touchcancel", over, { signal: life.signal });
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
