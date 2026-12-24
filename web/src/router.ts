import { useSyncExternalStore } from "react";

// The few pages we have do not justify a router package. The server answers
// every unknown path with index.html, so these URLs survive a reload.

const changed = "scrinium:navigate";

/**
 * With replace, the back button skips the page we come from. The state belongs
 * to the entry in the history and must be plain JSON. See usePageState.
 */
export function navigate(path: string, { replace = false, state = null as unknown } = {}) {
  if (path !== window.location.pathname || state !== null) {
    if (replace) {
      window.history.replaceState(state, "", path);
    } else {
      window.history.pushState(state, "", path);
    }
    window.dispatchEvent(new Event(changed));
  }
}

/**
 * Reads an address from outside of the app, such as that of a notification. An
 * event is in the address there, but in the state of the page here.
 */
export function readLink(link: string): { path: string; state: unknown } {
  const [path, query = ""] = link.split("?");
  const params = new URLSearchParams(query);
  const id = Number(params.get("event"));
  return { path, state: Number.isSafeInteger(id) && id > 0 ? { event: { id, key: params.get("key") ?? "" } } : null };
}

export function followLink(link: string) {
  const { path, state } = readLink(link);
  navigate(path, { state });
}

function subscribe(callback: () => void) {
  window.addEventListener("popstate", callback);
  window.addEventListener(changed, callback);
  return () => {
    window.removeEventListener("popstate", callback);
    window.removeEventListener(changed, callback);
  };
}

export function usePath(): string {
  return useSyncExternalStore(subscribe, () => window.location.pathname);
}

/** What navigate stored with this page. It survives going back and reloading. */
export function usePageState<T>(): T | null {
  // As text, because React needs the same value until something changes.
  return JSON.parse(useSyncExternalStore(subscribe, () => JSON.stringify(window.history.state)));
}
