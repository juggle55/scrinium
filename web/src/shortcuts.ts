import { useEffect, useRef } from "react";

/** All shortcuts, as the overview shows them. */
export const shortcuts: [keys: string, what: string][] = [
  ["/", "Search"],
  ["j / k", "Open the next or previous message"],
  ["Esc", "Clear the selection, close the message, or leave the search"],
  ["x", "Select the open message"],
  ["e", "Archive"],
  ["#", "Delete"],
  ["u", "Mark as unread or read"],
  ["s", "Flag or unflag"],
  ["r", "Reply"],
  ["a", "Reply all"],
  ["f", "Forward"],
  ["c", "Write a new message"],
  ["?", "Show this overview"],
];

/** Only on the calendar pages. */
export const calendarShortcuts: [keys: string, what: string][] = [
  ["t", "Go to today"],
  ["j / k", "Next or previous period"],
  ["m / w / d / l", "Month, week, day or list"],
  ["Esc", "Close the event"],
];

const repeatable = "jk";
/** On some keyboards these need Alt or AltGr. */
const special = "#?/";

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
