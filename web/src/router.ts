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
    // What is chosen in the drawer takes the place of its entry.
    if (replace || drawerOpen()) {
      window.history.replaceState(state, "", path);
    } else {
      window.history.pushState(state, "", path);
    }
    window.dispatchEvent(new Event(changed));
  }
}

// The drawer with the folders is an entry in the history, so that the back button and the
// back gesture close it, and not the page below.

type DrawerState = { drawer?: true };

const drawerOpen = () => (window.history.state as DrawerState | null)?.drawer === true;

export const useDrawer = () => usePageState<DrawerState>()?.drawer === true;

export function openDrawer() {
  if (!drawerOpen()) {
    window.history.pushState({ ...window.history.state, drawer: true } satisfies DrawerState, "");
    window.dispatchEvent(new Event(changed));
  }
}

/** Does nothing if it is closed already, for example because something in it was chosen. */
export function closeDrawer() {
  if (drawerOpen()) {
    window.history.back();
  }
}

/** The state of this page, to give to another one. */
export function pageState(): unknown {
  const { drawer: _, ...state } = (window.history.state ?? {}) as DrawerState;
  return Object.keys(state).length > 0 ? state : null;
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
