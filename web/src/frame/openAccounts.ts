// Which accounts and shares show their folders in the column. Only this device remembers it, until the user logs out.

import { createStore } from "../store";

const key = "scrinium.openAccounts";

/** Undefined until something was opened or closed. Then the first account is open. */
function load(): string[] | undefined {
  try {
    window.localStorage.removeItem("scrinium.openFolders"); // from before there were sections
    const stored: unknown = JSON.parse(window.localStorage.getItem(key) ?? "null");
    return Array.isArray(stored) ? stored.filter((s) => typeof s === "string") : undefined;
  } catch {
    return undefined; // no storage, as in some private windows
  }
}

const opened = createStore<string[] | undefined>(load());

function store(next: string[] | undefined) {
  opened.set(next);
  try {
    if (next) {
      window.localStorage.setItem(key, JSON.stringify(next));
    } else {
      window.localStorage.removeItem(key);
    }
  } catch {
    // Only until the page is loaded again.
  }
}

/** Names are "3" for an account and "s3" for a share. first is the account that is open at the beginning. */
export function useOpenAccounts(first: string | undefined) {
  const now = opened.use() ?? (first === undefined ? [] : [first]);
  return (name: string) => ({
    open: now.includes(name),
    onToggle: () => store(now.includes(name) ? now.filter((n) => n !== name) : [...now, name]),
  });
}

export const forgetOpenAccounts = () => store(undefined);
