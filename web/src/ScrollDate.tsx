import { useEffect, useRef, useState, type RefObject } from "react";
import { fullDate } from "./format";

/** Whether the mouse holds the scroll bar. Some browsers do not say when it lets go, only that it moves without a button. */
export function useHeldBar(scroller: RefObject<HTMLDivElement | null>): boolean {
  const [held, setHeld] = useState(false);
  useEffect(() => {
    const element = scroller.current;
    const down = (e: PointerEvent) => {
      if (e.target === element && e.pointerType === "mouse" && e.offsetX >= element!.clientWidth) {
        setHeld(true);
      }
    };
    element?.addEventListener("pointerdown", down);
    return () => element?.removeEventListener("pointerdown", down);
  });
  useEffect(() => {
    if (!held) {
      return;
    }
    const life = new AbortController();
    const listen = { signal: life.signal, capture: true };
    const end = () => setHeld(false);
    window.addEventListener("pointerup", end, listen);
    window.addEventListener("mouseup", end, listen);
    window.addEventListener("blur", end, listen);
    window.addEventListener("pointermove", (e) => e.buttons === 0 && end(), listen);
    return () => life.abort();
  }, [held]);
  return held;
}

/** In milliseconds: the date stays for so long after the list has come to rest. */
const stays = 1000;

/**
 * Whether someone has scrolled by more than what is on the screen, with the wheel or a finger, and until shortly after. Below
 * that, the date would only flicker over the list. What moves the list by itself does not count, such as the next message.
 */
export function useScrolledFar(scroller: RefObject<HTMLDivElement | null>): boolean {
  const [far, setFar] = useState(false);
  const listening = useRef<{ to: HTMLDivElement; life: AbortController }>(undefined);
  // The list is drawn again with each movement, before this hears of it. So it goes on listening as long as the element is the
  // same, or it would miss all of them.
  useEffect(() => {
    const element = scroller.current;
    if (listening.current?.to === element) {
      return;
    }
    listening.current?.life.abort();
    listening.current = undefined;
    if (!element) {
      return;
    }
    const life = new AbortController();
    listening.current = { to: element, life };
    const w = { mine: false, last: 0, sum: 0, timer: 0 };
    const rest = () => {
      window.clearTimeout(w.timer);
      w.timer = window.setTimeout(() => {
        w.mine = false;
        setFar(false);
      }, stays);
    };
    const begin = () => {
      if (!w.mine) {
        Object.assign(w, { mine: true, last: element.scrollTop, sum: 0 });
      }
      rest();
    };
    // Also what goes on after the finger has left the screen.
    const moved = () => {
      if (w.mine) {
        w.sum += Math.abs(element.scrollTop - w.last);
        w.last = element.scrollTop;
        if (w.sum > element.clientHeight) {
          setFar(true);
        }
        rest();
      }
    };
    const listen = { passive: true, signal: life.signal };
    element.addEventListener("wheel", begin, listen);
    element.addEventListener("touchmove", begin, listen);
    element.addEventListener("scroll", moved, listen);
    life.signal.addEventListener("abort", () => window.clearTimeout(w.timer));
  });
  useEffect(
    () => () => {
      listening.current?.life.abort();
      listening.current = undefined;
    },
    [],
  );
  return far;
}

type Props = {
  scroller: RefObject<HTMLDivElement | null>;
  /** The time of the first message on the screen. */
  at: string;
  /** So many pixels at the end are taken by a button that floats there. */
  below?: number;
};

/** Next to the scroll bar: from when the messages there are. In a long list, a bar alone says little. */
export function ScrollDate({ scroller, at, below = 0 }: Props) {
  const { offsetTop = 0, clientHeight = 0, scrollHeight = 0, scrollTop = 0 } = scroller.current ?? {};
  const share = scrollTop / Math.max(1, scrollHeight - clientHeight);
  return (
    <div aria-hidden data-scroll-date className="pointer-events-none absolute right-6 z-10 rounded-control bg-accent px-3 py-1.5 text-13 font-medium text-on-accent" style={{ top: offsetTop + 8 + share * Math.max(0, clientHeight - 48 - below) }}>
      {fullDate(at)}
    </div>
  );
}
