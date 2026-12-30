import { useEffect, useRef } from "react";
import type { Texts } from "./i18n";

type Shortcut = [keys: string, what: keyof Texts["shortcuts"]["keys"]];

/** All shortcuts, as the overview shows them. */
export const shortcuts: Shortcut[] = [
  ["/", "search"],
  ["j / k", "step"],
  ["n / p", "stepInside"],
  ["Esc", "escape"],
  ["x", "select"],
  ["e", "archive"],
  ["v", "move"],
  ["t", "tag"],
  ["z", "putAway"],
  ["!", "junk"],
  ["#", "delete"],
  ["u", "seen"],
  ["s", "flag"],
  ["r", "reply"],
  ["a", "replyAll"],
  ["f", "forward"],
  ["c", "write"],
  ["?", "help"],
];

/** Only on the calendar pages. */
export const calendarShortcuts: Shortcut[] = [
  ["c", "newEvent"],
  ["t", "today"],
  ["j / k", "period"],
  ["m / w / d / l", "views"],
  ["Esc", "closeEvent"],
];

/** Only on the contacts pages. */
export const contactShortcuts: Shortcut[] = [
  ["c", "newContact"],
  ["/", "filterContacts"],
  ["j / k", "stepContact"],
  ["Esc", "closeContact"],
];

/** Only on the pages with tasks. */
export const taskShortcuts: Shortcut[] = [
  ["c", "newTask"],
  ["j / k", "stepTask"],
  ["e", "tickTask"],
  ["Esc", "closeTask"],
];

const repeatable = "jk";
/** On some keyboards these need Alt or AltGr. */
const special = "#?/!";

/** Calls a function when its key is pressed, except while typing. */
export function useShortcuts(actions: Record<string, () => void>) {
  const latest = useRef(actions);
  latest.current = actions;
  useEffect(() => {
    function onKey(event: KeyboardEvent) {
      const action = Object.hasOwn(latest.current, event.key) ? latest.current[event.key] : undefined;
      const typing = (event.target as HTMLElement).closest(
        "input:not([type=checkbox]), textarea, select, [contenteditable]",
      );
      if (
        !action ||
        typing ||
        event.defaultPrevented ||
        document.querySelector("dialog[open]") ||
        (event.repeat && !repeatable.includes(event.key)) ||
        ((event.ctrlKey || event.metaKey || event.altKey) && !special.includes(event.key))
      ) {
        return;
      }
      event.preventDefault(); // otherwise "c" would end up in the new message
      action();
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);
}
