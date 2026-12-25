// Whether today's events are hidden next to the mail. Only this device remembers it, until
// the user logs out.

import { createStore } from "../store";

const key = "scrinium.hideToday";

/** Storage can be missing, full or forbidden, as in private windows. Then the choice lasts as long as the page. */
function stored(action: (storage: Storage) => string | null | void) {
  try {
    return action(window.localStorage) ?? null;
  } catch {
    return null;
  }
}

const hidden = createStore(stored((s) => s.getItem(key)) === "1");

export const useTodayHidden = hidden.use;

export function hideToday(hide: boolean) {
  hidden.set(hide);
  stored((s) => (hide ? s.setItem(key, "1") : s.removeItem(key)));
}

export const forgetToday = () => hideToday(false);
