import { useEffect, useState, type RefObject } from "react";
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

type Props = {
  scroller: RefObject<HTMLDivElement | null>;
  /** The time of the first message on the screen. */
  at: string;
};

/** Next to the scroll bar: from when the messages there are. In a long list, a bar alone says little. */
export function ScrollDate({ scroller, at }: Props) {
  const { offsetTop = 0, clientHeight = 0, scrollHeight = 0, scrollTop = 0 } = scroller.current ?? {};
  const share = scrollTop / Math.max(1, scrollHeight - clientHeight);
  return (
    <div aria-hidden data-scroll-date className="pointer-events-none absolute right-6 z-10 rounded-control bg-accent px-3 py-1.5 text-13 font-medium text-on-accent" style={{ top: offsetTop + 8 + share * Math.max(0, clientHeight - 48) }}>
      {fullDate(at)}
    </div>
  );
}
