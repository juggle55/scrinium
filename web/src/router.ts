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
    leave(() => {
      // What is chosen in the drawer takes the place of its entry.
      if (replace || drawerOpen()) {
        window.history.replaceState(numbered(state, at()), "", path);
      } else {
        window.history.pushState(numbered(state, at() + 1), "", path);
      }
      window.dispatchEvent(new Event(changed));
    });
  }
}

// Every entry knows its number, because the browser does not say whether someone went back
// or forward, and how far. usePageState and pageState leave it out.

type Numbered = { at?: number };

const at = () => (window.history.state as Numbered | null)?.at ?? 0;
const numbered = (state: unknown, at: number) => ({ ...(state as object | null), at }) satisfies Numbered;

function withoutNumber(entry: unknown): object | null {
  const { at: _, ...state } = (entry ?? {}) as Numbered;
  return Object.keys(state).length > 0 ? state : null;
}

// Pages that would lose something ask before they are left. See useAskFirst.

type Ask = (go: () => void) => void;

const asking = new Set<Ask>();
/** The entry of the page that asks. */
let kept: { at: number; path: string; state: unknown } | undefined;
/** How far the user wanted to go, while the browser is on its way back to the page that asks. */
let wanted: number | undefined;

/** Calls ask before anything leads away from this page, until the function that it returns is called. */
export function holdPage(ask: Ask): () => void {
  if (asking.size === 0) {
    kept = { at: at(), path: window.location.pathname, state: window.history.state };
    // Before those of subscribe, so that no component notices that the browser has moved.
    window.addEventListener("popstate", moved, { capture: true });
    window.addEventListener("beforeunload", warn);
  }
  asking.add(ask);
  return () => {
    asking.delete(ask);
    if (asking.size === 0) {
      letGo();
    }
  };
}

function letGo() {
  asking.clear();
  kept = wanted = undefined;
  window.removeEventListener("popstate", moved, { capture: true });
  window.removeEventListener("beforeunload", warn);
}

/** Does what leads away from this page, or what is on it. If something would be lost, it asks first. */
export function leave(go: () => void) {
  const [ask] = asking;
  if (!ask) {
    go();
    return;
  }
  ask(() => {
    letGo();
    go();
  });
}

/** The browser asks in its own words. */
const warn = (e: Event) => e.preventDefault();

/** Nothing can stop the back button, so this goes to the page again, and then asks. */
function moved(e: Event) {
  e.stopImmediatePropagation();
  const by = at() - kept!.at;
  if (by === 0 && wanted !== undefined) {
    const steps = wanted;
    wanted = undefined;
    leave(() => window.history.go(steps));
    return;
  }
  wanted = by || -1; // entries from before an update have no number
  window.history.go(-wanted);
}

// The drawer with the folders is an entry in the history, so that the back button and the
// back gesture close it, and not the page below.

type DrawerState = { drawer?: true };

const drawerOpen = () => (window.history.state as DrawerState | null)?.drawer === true;

export const useDrawer = () => usePageState<DrawerState>()?.drawer === true;

export function openDrawer() {
  if (!drawerOpen()) {
    window.history.pushState({ ...window.history.state, drawer: true, at: at() + 1 } satisfies DrawerState & Numbered, "");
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
  return withoutNumber(state);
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
  return useSyncExternalStore(subscribe, () => (wanted === undefined ? window.location.pathname : kept!.path));
}

/** What navigate stored with this page. It survives going back and reloading. */
export function usePageState<T>(): T | null {
  // As text, because React needs the same value until something changes.
  return JSON.parse(useSyncExternalStore(subscribe, () => JSON.stringify(withoutNumber(wanted === undefined ? window.history.state : kept!.state))));
}
