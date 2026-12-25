import { useRef, type TouchEvent } from "react";
import { swiped, type Point } from "./swipe.ts";

const place = ({ clientX: x, clientY: y }: { clientX: number; clientY: number }): Point => ({ x, y });

/** Follows one finger that goes sideways. Without onSwipe, it does nothing. The browser still scrolls and zooms as always. */
export function useSwipe(onSwipe: ((direction: 1 | -1) => void) | undefined) {
  const start = useRef<Point>(undefined);
  if (!onSwipe) {
    return {};
  }
  return {
    onTouchStart: (e: TouchEvent) => {
      // Two fingers zoom, and in a page that is enlarged, one moves it.
      start.current = e.touches.length === 1 && (window.visualViewport?.scale ?? 1) <= 1.01 ? place(e.touches[0]) : undefined;
    },
    onTouchEnd: (e: TouchEvent) => {
      const direction = start.current && e.touches.length === 0 ? swiped(start.current, place(e.changedTouches[0]), window.innerWidth) : 0;
      start.current = undefined;
      if (direction) {
        onSwipe(direction);
      }
    },
    onTouchCancel: () => {
      start.current = undefined;
    },
  };
}
