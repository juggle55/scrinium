import { useEffect, useRef, useState, type PointerEvent as ReactPointerEvent, type ReactNode } from "react";
import { edge } from "../calendar/swipe.ts";
import { holdTouch } from "../holding.ts";
import { Icon } from "./Icon";
import type { IconName } from "./icons.ts";
import { direction, settled, size, type Side } from "./swiping.ts";

export type SwipeAction = {
  /** Below the icon. */
  label: string;
  icon: IconName;
  look?: keyof typeof looks;
  run: () => void;
};
/** What is at the beginning of the row, for a finger that goes to the right, and at its end. The outermost one is first and last. */
export type SwipeActions = Record<Side, SwipeAction[]>;

const looks = {
  main: "bg-accent text-on-accent",
  plain: "bg-selected text-text",
  danger: "bg-danger text-on-danger",
};

type Props = {
  /** Asked when a finger begins. Without it, nothing happens. */
  actions?: () => SwipeActions;
  children: ReactNode;
};

const slow = 200;

/**
 * A row that a finger moves aside, to the actions below it. They stay until one of them is chosen, or something else is
 * touched. Moving it on over more than half of the row does the outermost one at once. A mouse and the keyboard have other ways.
 */
export function SwipeRow({ actions, children }: Props) {
  const around = useRef<HTMLDivElement>(null);
  const row = useRef<HTMLDivElement>(null);
  const below = useRef<HTMLDivElement>(null);
  /** Whose actions are drawn. */
  const [side, setSide] = useState<Side>();
  const [open, setOpen] = useState<Side>();
  /** So far that letting go does the outermost one. */
  const [far, setFar] = useState(false);
  const life = useRef<AbortController>(undefined);
  const timer = useRef<number>(undefined);
  useEffect(
    () => () => {
      life.current?.abort();
      window.clearTimeout(timer.current);
    },
    [],
  );
  const offered = side && actions?.()[side];

  /** Puts the row there. The page is not drawn anew for each step of a finger. */
  const place = (x: number, moving: boolean) => {
    if (row.current) {
      row.current.style.transition = moving ? "none" : "";
      row.current.style.transform = x ? `translateX(${x}px)` : "";
    }
    if (below.current && x) {
      below.current.style.width = `${Math.abs(x)}px`;
    }
  };
  const settle = (to?: Side) => {
    const n = to ? (actions?.()[to].length ?? 0) : 0;
    place(to === "end" ? -n * size : n * size, false);
    setOpen(n > 0 ? to : undefined);
    setFar(false);
    window.clearTimeout(timer.current);
    if (n === 0) {
      timer.current = window.setTimeout(() => setSide(undefined), slow); // it is seen until the row is back
    }
  };
  const latest = useRef(settle);
  latest.current = settle;

  // Without actions, such as while messages are selected, it goes back.
  const possible = !!actions;
  useEffect(() => {
    if (!possible && open) {
      latest.current();
    }
  }, [possible, open]);

  // Touching anything else only closes it.
  useEffect(() => {
    if (!open) {
      return;
    }
    const control = new AbortController();
    const listen = { signal: control.signal, capture: true };
    document.addEventListener("pointerdown", (e) => {
      const at = e.target as Node;
      if (around.current?.contains(at)) {
        return;
      }
      if (around.current?.closest("ul")?.contains(at)) {
        swallowClick();
      }
      latest.current();
    }, listen);
    document.addEventListener("scroll", () => latest.current(), listen);
    document.addEventListener("keydown", (e) => e.key === "Escape" && (e.stopPropagation(), latest.current()), listen);
    return () => control.abort();
  }, [open]);

  function begin(e: ReactPointerEvent) {
    // Phones go back from their left edge, and in a page that is enlarged, a finger moves it.
    if (!actions || e.pointerType !== "touch" || !e.isPrimary || e.clientX < edge || (window.visualViewport?.scale ?? 1) > 1.01 || (e.target as Element).closest("[data-swiped]")) {
      return;
    }
    const { pointerId, clientX, clientY } = e;
    const all = actions();
    const width = around.current?.clientWidth ?? 0;
    const from = !open ? 0 : all[open].length * size * (open === "end" ? -1 : 1);
    let x: number | undefined; // since it goes sideways
    life.current?.abort();
    const control = (life.current = new AbortController());
    const listen = { signal: control.signal };
    // Otherwise the browser takes it for the beginning of a scroll, and ignores a tap on an action right after it.
    holdTouch(e.target as Element, () => x !== undefined);
    const end = () => {
      control.abort();
      if (x === undefined) {
        if (open) {
          swallowClick(); // it only closes
          settle();
        }
        return;
      }
      const to = settled(x, width, { start: all.start.length, end: all.end.length });
      if (to?.at === "far") {
        const list = all[to.side];
        settle();
        (to.side === "end" ? list.at(-1) : list[0])?.run();
      } else {
        settle(to?.side);
      }
    };
    // Not while capturing: once the row is held, it is dragged, and these are kept from here.
    window.addEventListener("pointermove", (m) => {
      if (m.pointerId !== pointerId) {
        return;
      }
      const [dx, dy] = [m.clientX - clientX, m.clientY - clientY];
      if (x === undefined) {
        const way = direction(dx, dy);
        if (way === undefined) {
          return;
        }
        if (way === "scroll") {
          control.abort();
          return;
        }
        window.clearTimeout(timer.current);
      }
      const wanted = from + dx;
      const at: Side = wanted < 0 ? "end" : "start";
      x = all[at].length > 0 ? Math.max(-width, Math.min(width, wanted)) : 0;
      if (x) {
        setSide(at);
      }
      setFar(settled(x, width, { start: all.start.length, end: all.end.length })?.at === "far");
      place(x, true);
    }, listen);
    window.addEventListener("pointerup", (u) => u.pointerId === pointerId && end(), listen);
    window.addEventListener("pointercancel", (c) => {
      if (c.pointerId === pointerId) {
        control.abort();
        if (x !== undefined) {
          settle();
        }
      }
    }, listen);
  }

  return (
    <div ref={around} onPointerDown={begin} className="relative touch-pan-y touch-pinch-zoom overflow-hidden md:rounded-row">
      {side && offered && (
        <div
          ref={(element) => {
            below.current = element;
            // Drawn after the first step of the finger.
            if (element && !element.style.width) {
              element.style.width = `${Math.abs(new DOMMatrix(getComputedStyle(row.current!).transform).m41)}px`;
            }
          }}
          data-swiped={side}
          inert={!open}
          className={`absolute inset-y-0 flex overflow-hidden ${side === "end" ? "right-0" : "left-0"}`}
        >
          {offered.map(({ label, icon, look = "plain", run }, i) => {
            const outermost = i === (side === "end" ? offered.length - 1 : 0);
            return (
              <button
                key={label}
                type="button"
                onClick={() => {
                  settle();
                  run();
                }}
                className={`flex min-w-0 flex-1 flex-col items-center justify-center gap-1 overflow-hidden px-1 text-12 font-semibold focus-visible:-outline-offset-2 ${looks[look]} ${far && !outermost ? "hidden" : ""}`}
              >
                <Icon name={icon} size={20} />
                <span className="max-w-full truncate">{label}</span>
              </button>
            );
          })}
        </div>
      )}
      <div
        ref={row}
        onClickCapture={(e) => {
          if (open) {
            e.preventDefault();
            e.stopPropagation();
            settle();
          }
        }}
        className="relative bg-surface-list transition-transform duration-200 motion-reduce:transition-none"
      >
        {children}
      </div>
    </div>
  );
}

/** The tap that closes the actions opens nothing. Its click comes some time after the finger is gone. */
function swallowClick() {
  const life = new AbortController();
  const listen = { signal: life.signal, capture: true };
  window.addEventListener("click", (e) => {
    e.preventDefault();
    e.stopPropagation();
    life.abort();
  }, listen);
  window.addEventListener("pointerup", () => setTimeout(() => life.abort(), 400), listen);
  window.addEventListener("pointercancel", () => life.abort(), listen);
  // The next touch means something of its own. The one that is beginning now has been here already.
  window.addEventListener("pointerdown", () => life.abort(), listen);
}
