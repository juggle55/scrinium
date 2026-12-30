import { useEffect, useRef, type PointerEvent as ReactPointerEvent, type ReactNode } from "react";
import { holdTouch, useHoldable } from "../holding.ts";
import { t } from "../i18n";
import type { Dropping } from "./dropping.ts";
import { IconButton } from "./IconButton";
import { closes, direction } from "./swiping.ts";

/** As long as the transition. */
const slide = 200;

type Props = {
  label: string;
  onClose: () => void;
  children: ReactNode;
  /** The width. */
  className?: string;
};

/**
 * Slides over the page from the left. A modal dialog, so the browser keeps the focus
 * inside and handles Escape. A click next to it closes it, too, and so does a finger that
 * moves it back to the left, from anywhere on the page. It is open as long as it is mounted.
 */
export function Drawer({ label, onClose, children, className = "w-79 max-w-[85vw]" }: Props) {
  const ref = useRef<HTMLDialogElement>(null);
  useHoldable(ref);
  const life = useRef<AbortController>(undefined);
  const timer = useRef<number>(undefined);
  useEffect(
    () => () => {
      life.current?.abort();
      window.clearTimeout(timer.current);
    },
    [],
  );

  function begin(e: ReactPointerEvent) {
    const dialog = ref.current!;
    if (e.pointerType !== "touch" || !e.isPrimary || (window.visualViewport?.scale ?? 1) > 1.01) {
      return;
    }
    life.current?.abort(); // of one that was never let go
    const control = (life.current = new AbortController());
    const listen = { signal: control.signal };
    const { pointerId, clientX, clientY } = e;
    const { width, right } = dialog.getBoundingClientRect();
    /** Since it goes sideways: how far, and where the finger was a moment ago. */
    let x: number | undefined;
    let recent = [{ x: clientX, at: e.timeStamp }];
    // Otherwise the browser scrolls, or takes the end for a click.
    holdTouch(e.target as Element, () => x !== undefined);

    const settle = (close: boolean) => {
      control.abort();
      if (x === undefined) {
        return;
      }
      dialog.style.transition = "";
      dialog.style.transform = close ? `translateX(${-right}px)` : "";
      if (close) {
        timer.current = window.setTimeout(onClose, matchMedia("(prefers-reduced-motion: reduce)").matches ? 0 : slide);
      }
    };
    window.addEventListener("pointermove", (m) => {
      if (m.pointerId !== pointerId) {
        return;
      }
      const dx = m.clientX - clientX;
      if (x === undefined) {
        const way = direction(dx, m.clientY - clientY);
        if (way === undefined) {
          return;
        }
        if (way === "scroll" || dx > 0) {
          control.abort();
          return;
        }
      }
      x = Math.min(0, dx);
      recent = [...recent.filter((r) => m.timeStamp - r.at < 100), { x: m.clientX, at: m.timeStamp }];
      dialog.style.transition = "none";
      dialog.style.transform = `translateX(${x}px)`;
    }, listen);
    window.addEventListener("pointerup", (u) => {
      if (u.pointerId === pointerId) {
        const [from] = recent;
        settle(closes(x ?? 0, width, (u.clientX - from.x) / Math.max(1, u.timeStamp - from.at)));
      }
    }, listen);
    window.addEventListener("pointercancel", (c) => c.pointerId === pointerId && settle(false), listen);
    // The second finger wants something else.
    window.addEventListener("pointerdown", (d) => d.pointerId !== pointerId && settle(false), listen);
  }

  useEffect(() => {
    const dialog = ref.current!;
    dialog.showModal();
    // Not on the first button, which may be that of the user.
    dialog.querySelector<HTMLElement>("[data-close]")?.focus();
    return () => dialog.close();
  }, []);
  return (
    <dialog
      ref={ref}
      aria-label={label}
      onCancel={(e) => {
        e.preventDefault(); // React removes it
        onClose();
      }}
      // Some browsers do not ask before they close it.
      onClose={() => !ref.current?.open && onClose()}
      onClick={(e) => e.target === ref.current && onClose()}
      onPointerDown={begin}
      className={`m-0 h-full touch-pan-y touch-pinch-zoom transition-transform duration-200 motion-reduce:transition-none max-h-none bg-surface-side p-0 text-text shadow-float backdrop:bg-shade/45 ${className}`}
    >
      <div data-drawer className="flex h-full flex-col [--around:var(--surface-side)]">
        {children}
      </div>
    </dialog>
  );
}

type ContentProps = {
  /** A title, or on phones the button of the user. */
  head: ReactNode;
  /** What the list is, for screen readers. */
  label: string;
  onClose: () => void;
  /** What is always in view at the end, such as the settings. */
  foot?: ReactNode;
  /** What happens while something is dragged over the list. */
  drop?: Dropping;
  children: ReactNode;
};

/** What is in the drawer: who is logged in or a title, then the folders, then the foot. */
export function DrawerContent({ head, label, onClose, foot, drop, children }: ContentProps) {
  return (
    <>
      <div className="mt-1.5 flex h-15 shrink-0 items-center justify-between gap-2 pr-3.5 pl-4">
        {typeof head === "string" ? <span className="text-18 font-bold">{head}</span> : head}
        <IconButton data-close icon="close" label={t.blocks.close} onClick={onClose} />
      </div>
      <nav {...drop} aria-label={label} className="min-h-0 flex-1 touch-pan-y touch-pinch-zoom overflow-y-auto px-2.5 py-2">
        {children}
      </nav>
      {foot && <div className="mx-2.5 shrink-0 border-t border-line py-1.5">{foot}</div>}
    </>
  );
}
