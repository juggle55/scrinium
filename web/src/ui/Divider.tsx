import { useEffect, useRef, useState, type KeyboardEvent, type PointerEvent, type Ref } from "react";
import { useTouch } from "../screen";

type Props = {
  ref?: Ref<HTMLDivElement>;
  /** What it changes, such as "Width of the list". */
  label: string;
  /** What can be done with it, for the mouse. */
  hint: string;
  /** The width of what is on its left, and its limits, in pixels. */
  value: number;
  min: number;
  max: number;
  /** Called while it moves. */
  onMove: (width: number) => void;
  /** It has arrived. Undefined is where it was before. */
  onDone: (width: number | undefined) => void;
  /** Back to the usual width. */
  onReset: () => void;
};

/** A click may shake this much. */
const threshold = 3;
const step = 16;

/** The line between two parts of a page, to pull or to move with the arrow keys. It lies over the line that the left one draws. */
export function Divider({ ref, label, hint, value, min, max, onMove, onDone, onReset }: Props) {
  const touch = useTouch();
  const [pulled, setPulled] = useState(false);
  const pull = useRef<{ x: number; from: number; to?: number }>(undefined);
  const within = (width: number) => Math.round(Math.min(max, Math.max(min, width)));

  function end(keep: boolean) {
    const now = pull.current;
    pull.current = undefined;
    setPulled(false);
    if (now?.to !== undefined) {
      onDone(keep ? now.to : undefined);
    }
  }
  const giveUp = useRef(() => {});
  giveUp.current = () => end(false);
  useEffect(() => {
    if (!pulled) {
      return;
    }
    // Before any shortcut, and wherever the focus is.
    const escape = (e: globalThis.KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        giveUp.current();
      }
    };
    window.addEventListener("keydown", escape, true);
    return () => window.removeEventListener("keydown", escape, true);
  }, [pulled]);
  const pointer = {
    onPointerDown: (e: PointerEvent<HTMLElement>) => {
      if (e.button === 0 && e.isPrimary) {
        // It also hears of the pointer over a message, which is a page of its own.
        e.currentTarget.setPointerCapture(e.pointerId);
        pull.current = { x: e.clientX, from: value };
        setPulled(true);
      }
    },
    onPointerMove: (e: PointerEvent) => {
      const now = pull.current;
      if (now && (now.to !== undefined || Math.abs(e.clientX - now.x) >= threshold)) {
        now.to = within(now.from + e.clientX - now.x);
        onMove(now.to);
      }
    },
    onPointerUp: () => end(true),
    onPointerCancel: () => end(false),
    onLostPointerCapture: () => end(false), // nothing after one of the others
  };

  function onKeyDown(e: KeyboardEvent) {
    const to = { ArrowLeft: value - step, ArrowRight: value + step, Home: min, End: max }[e.key];
    if (e.ctrlKey || e.metaKey || e.altKey || (to === undefined && e.key !== "Enter")) {
      return;
    }
    e.preventDefault();
    if (to === undefined) {
      onReset();
    } else {
      onDone(within(to));
    }
  }
  return (
    <div data-bar className="relative z-10 w-0 shrink-0">
      <div
        ref={ref}
        role="separator"
        aria-orientation="vertical"
        aria-label={label}
        aria-valuenow={Math.round(value)}
        aria-valuemin={Math.round(min)}
        aria-valuemax={Math.round(max)}
        title={hint}
        tabIndex={0}
        data-pulled={pulled || undefined}
        {...pointer}
        onMouseDown={(e) => e.preventDefault()} // selects no text
        onDoubleClick={onReset}
        onKeyDown={onKeyDown}
        className={`group absolute inset-y-0 flex cursor-col-resize touch-none items-center outline-none select-none ${touch ? "-left-3.5 w-7 justify-center" : "-left-px w-2.5" /* not over the scroll bar of the list */}`}
      >
        <span className="h-full w-0.75 group-hover:bg-accent/40 group-focus-visible:bg-focus group-data-pulled:bg-accent" />
        {touch && <span className="absolute h-10 w-1.25 rounded-full bg-line-strong" />}
      </div>
    </div>
  );
}
