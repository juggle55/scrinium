import type { KeyboardEvent } from "react";

const forward = ["ArrowDown", "ArrowRight"];
const back = ["ArrowUp", "ArrowLeft"];

/** Where the keys lead from here, or undefined for all other keys. At the ends it goes on at the other one. */
export function step(key: string, at: number, count: number): number | undefined {
  if (count === 0) {
    return undefined;
  }
  if (key === "Home") {
    return 0;
  }
  if (key === "End") {
    return count - 1;
  }
  const by = forward.includes(key) ? 1 : back.includes(key) ? -1 : 0;
  return by === 0 ? undefined : at < 0 ? (by > 0 ? 0 : count - 1) : (at + by + count) % count;
}

/** For onKeyDown of what holds several buttons: the arrow keys, Home and End move between them. */
export function moveFocus(e: KeyboardEvent<HTMLElement>) {
  const target = e.target as HTMLElement;
  if (e.defaultPrevented || e.altKey || e.ctrlKey || e.metaKey || target.closest("input, textarea, select, [contenteditable]")) {
    return;
  }
  const buttons = [...e.currentTarget.querySelectorAll<HTMLElement>("button:not(:disabled), a[href]")];
  const next = step(e.key, buttons.indexOf(target), buttons.length);
  if (next !== undefined) {
    e.preventDefault();
    buttons[next].focus();
  }
}
