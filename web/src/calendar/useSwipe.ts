import { useEffect, useRef, type RefObject } from "react";
import { edge, swiped, type Point } from "./swipe.ts";

const place = ({ clientX: x, clientY: y }: Touch): Point => ({ x, y });

/**
 * Follows one finger that goes sideways over an element. Without onSwipe, it does nothing.
 * Browsers go back when a finger moves to the right, some of them from anywhere on the page.
 * That stays so at the edges; in between, the finger belongs to the calendar.
 */
export function useSwipe(ref: RefObject<HTMLElement | null>, onSwipe: ((direction: 1 | -1) => void) | undefined) {
  const latest = useRef(onSwipe);
  latest.current = onSwipe;
  const active = !!onSwipe;
  useEffect(() => {
    const element = ref.current;
    if (!active || !element) {
      return;
    }
    let start: Point | undefined;
    const begin = (e: TouchEvent) => {
      const at = place(e.touches[0]);
      // Two fingers zoom, and in a page that is enlarged, one moves it.
      const ours = e.touches.length === 1 && (window.visualViewport?.scale ?? 1) <= 1.01 && at.x >= edge && at.x <= window.innerWidth - edge;
      start = ours ? at : undefined;
    };
    const go = (e: TouchEvent) => {
      const at = place(e.touches[0]);
      if (start && e.cancelable && Math.abs(at.x - start.x) > Math.abs(at.y - start.y)) {
        e.preventDefault();
      }
    };
    const end = (e: TouchEvent) => {
      const direction = start && e.touches.length === 0 ? swiped(start, place(e.changedTouches[0]), window.innerWidth) : 0;
      start = undefined;
      if (direction) {
        latest.current?.(direction);
      }
    };
    const cancel = () => (start = undefined);
    element.addEventListener("touchstart", begin, { passive: true });
    // React would listen passively, and then the browser could not be kept from going back.
    element.addEventListener("touchmove", go, { passive: false });
    element.addEventListener("touchend", end);
    element.addEventListener("touchcancel", cancel);
    return () => {
      element.removeEventListener("touchstart", begin);
      element.removeEventListener("touchmove", go);
      element.removeEventListener("touchend", end);
      element.removeEventListener("touchcancel", cancel);
    };
  }, [ref, active]);
}
