import { useSyncExternalStore } from "react";
import { breakpoints, type Screen } from "./place.ts";

const above = (rem: number) => window.matchMedia(`(width >= ${rem}rem)`);

/** Follows a question to the browser, such as how wide the window is. */
function subscribe(callback: () => void) {
  const queries = [above(breakpoints.medium), above(breakpoints.wide), noMouse()];
  queries.forEach((q) => q.addEventListener("change", callback));
  return () => queries.forEach((q) => q.removeEventListener("change", callback));
}

const read = (): Screen => (above(breakpoints.wide).matches ? "wide" : above(breakpoints.medium).matches ? "medium" : "phone");

/** How much room there is. */
export const useScreen = (): Screen => useSyncExternalStore(subscribe, read);

const noMouse = () => window.matchMedia("(hover: none)");

/** Whether nothing can appear only when the mouse is over it. */
export const useTouch = (): boolean => useSyncExternalStore(subscribe, () => noMouse().matches);

/** Heights that are calculated follow the size of the text, too. */
export const pixels = (rem: number) => rem * parseFloat(getComputedStyle(document.documentElement).fontSize);
