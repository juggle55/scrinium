// What everything has in common that a finger can hold and drag: events, messages, contacts and accounts.

import { useEffect, type RefObject } from "react";

/** A finger scrolls and swipes. It picks something up after it has stayed there for so many milliseconds, and shakes more than a mouse. */
export const holdTime = 400;
export const shaking = 10;

/** Browsers only wait for an answer to touches, and can be kept from scrolling, where such a listener is from the start. */
export function useHoldable(scroller: RefObject<HTMLElement | null>) {
  useEffect(() => {
    const life = new AbortController();
    scroller.current?.addEventListener("touchmove", () => {}, { passive: false, signal: life.signal });
    return () => life.abort();
  }, []);
}

/**
 * Keeps a finger from scrolling, swiping and clicking from when it holds something until it is gone. All of a touch goes to
 * the element where it began, even when that is no longer on the page because it is drawn anew somewhere else.
 */
export function holdTouch(target: Element, holds: () => boolean) {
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

/** Letting go is not a click, neither on what was held nor on what is below it. */
export function ignoreClick() {
  const life = new AbortController();
  const listen = { signal: life.signal, capture: true };
  window.addEventListener("click", (e) => {
    if (e.detail > 0) { // 0 is that of a key, such as Enter in the question that comes up right then
      e.preventDefault();
      e.stopPropagation();
    }
  }, listen);
  // The click comes right after the pointer has gone up.
  window.addEventListener("pointerup", () => setTimeout(() => life.abort()), listen);
  window.addEventListener("pointerdown", () => life.abort(), listen);
}
