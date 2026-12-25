import { useEffect, useState, useSyncExternalStore } from "react";
import { breakpoints, type Screen } from "./place.ts";

/** The widest first. */
const screens = ["widest", "wide", "large", "medium"] as const;

const above = (rem: number) => window.matchMedia(`(width >= ${rem}rem)`);

/** Follows a question to the browser, such as how wide the window is. */
function subscribe(callback: () => void) {
  const queries = [...screens.map((s) => above(breakpoints[s])), noMouse()];
  queries.forEach((q) => q.addEventListener("change", callback));
  return () => queries.forEach((q) => q.removeEventListener("change", callback));
}

const read = (): Screen => screens.find((s) => above(breakpoints[s]).matches) ?? "phone";

/** How much room there is. */
export const useScreen = (): Screen => useSyncExternalStore(subscribe, read);

const noMouse = () => window.matchMedia("(hover: none)");

/** Whether nothing can appear only when the mouse is over it. */
export const useTouch = (): boolean => useSyncExternalStore(subscribe, () => noMouse().matches);

/** Heights that are calculated follow the size of the text, too. */
export const pixels = (rem: number) => rem * parseFloat(getComputedStyle(document.documentElement).fontSize);

/**
 * How much of the bottom of the page the keyboard of a phone covers, in pixels. Phones
 * lay it over the page instead of making the page smaller. The size alone is not enough,
 * because Safari also moves the page up.
 */
export function useKeyboard(): number {
  const [covered, setCovered] = useState(0);
  useEffect(() => {
    const view = window.visualViewport;
    if (!view) {
      return;
    }
    // Zooming makes the visible part smaller, too, but no keyboard is there then.
    const measure = () => setCovered(view.scale > 1.01 ? 0 : Math.max(0, Math.round(window.innerHeight - view.height - view.offsetTop)));
    measure();
    view.addEventListener("resize", measure);
    view.addEventListener("scroll", measure);
    return () => {
      view.removeEventListener("resize", measure);
      view.removeEventListener("scroll", measure);
    };
  }, []);
  return covered;
}
