// What is closed in the columns of the calendar, the tasks and the contacts: accounts, what belongs to none, and
// people who share something.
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

export type FoldKind = "calendar" | "tasks" | "addressbook" | "groups";

/** Whether something is open, and how to change that: an account, what someone shares, or what belongs to nobody. */
export function useFold(kind: FoldKind) {
  const now = closed.use();
  return (of: { account?: number; owner?: string } = {}) => {
    const name = of.account !== undefined ? `${kind}@${of.account}` : of.owner !== undefined ? `${kind}:${of.owner}` : kind;
    return { open: !now.includes(name), onToggle: () => toggle(name) };
  };
}

function toggle(name: string) {
  const now = closed.get();
  store(now.includes(name) ? now.filter((n) => n !== name) : [...now, name]);
}

export const forgetClosedLists = () => store([]);
