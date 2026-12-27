// Which lists are closed in the columns of the calendar, the tasks and the contacts: one's own, and one for
// each person who shares something.
// Only this device remembers it, until the user logs out: the names of others are in it.

import { createStore } from "./store";

const key = "scrinium.closedLists";

/** Storage can be missing, full or forbidden, as in private windows. Then the choice lasts as long as the page. */
function load(): string[] {
  try {
    const stored: unknown = JSON.parse(window.localStorage.getItem(key) ?? "null");
    return Array.isArray(stored) ? stored.filter((s) => typeof s === "string") : [];
  } catch {
    return [];
  }
}

const closed = createStore(load());

function store(next: string[]) {
  closed.set(next);
  try {
    if (next.length > 0) {
      window.localStorage.setItem(key, JSON.stringify(next));
    } else {
      window.localStorage.removeItem(key);
    }
  } catch {
    // Only until the page is loaded again.
  }
}

/** Whether a list is open, and how to change that. Without an owner, it is one's own. */
export function useFold(kind: "calendar" | "tasks" | "addressbook" | "groups") {
  const now = closed.use();
  return (owner?: string) => {
    const name = owner === undefined ? kind : `${kind}:${owner}`;
    return { open: !now.includes(name), onToggle: () => toggle(name) };
  };
}

function toggle(name: string) {
  const now = closed.get();
  store(now.includes(name) ? now.filter((n) => n !== name) : [...now, name]);
}

export const forgetClosedLists = () => store([]);
