import { useSyncExternalStore } from "react";

// The few pages we have do not justify a router package. The server answers
// every unknown path with index.html, so these URLs survive a reload.

const changed = "scrinium:navigate";

/**
 * With replace, the back button skips the page we come from, and with over so many
 * entries below it, too. The state belongs to the entry in the history and must be
 * plain JSON. See usePageState.
 */
export function navigate(path: string, { replace = false, over = 0, state = null as unknown } = {}) {
  if (path === window.location.pathname && state === null) {
    return;
  }
  const go = (replace: boolean) => {
    arrive?.();
    // What is chosen in the drawer takes the place of its entry.
    if (replace || drawerOpen()) {
      window.history.replaceState(numbered(state, at()), "", path);
    } else {
      window.history.pushState(numbered(state, at() + 1), "", path);
    }
    if (kept) {
      kept.state = window.history.state;
    }
    window.dispatchEvent(new Event(changed));
  };
  if (over > 0) {
    leave(() => stepBack(over, () => go(true)));
  } else if (replace && path === window.location.pathname) {
    go(true); // still the same page
  } else {
    leave(() => go(replace));
  }
}

/** Ends the way back that is under way. Until then, nobody hears of the entry it leads to. */
let arrive: (() => void) | undefined;

/** Goes back by some entries, and then on from there. */
function stepBack(by: number, then: () => void) {
  const arrived = () => {
    arrive?.();
    then();
  };
  arrive = () => {
    arrive = undefined;
    window.removeEventListener("popstate", arrived);
  };
  window.addEventListener("popstate", arrived);
  window.history.go(-by);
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
/** The entry of the page that asks. For the components, nothing else is open meanwhile. */
let kept: { at: number; path: string; state: unknown } | undefined;
/** How far the user wanted to go, while the browser is on its way back to the page that asks. */
let wanted: number | undefined;
/** Nobody is logged in any more, but the login page is not there yet. */
let ended = false;

/** Calls ask before anything leads away from this page, until the function that it returns is called. */
export function holdPage(ask: Ask): () => void {
  if (asking.size === 0) {
    kept = { at: at(), path: window.location.pathname, state: window.history.state };
    window.addEventListener("popstate", moved);
    window.addEventListener("beforeunload", warn);
  }
  asking.add(ask);
  return () => {
    asking.delete(ask);
    if (asking.size === 0 && wanted === undefined && !ended) {
      letGo();
    }
  };
}

function letGo() {
  asking.clear();
  kept = wanted = undefined;
  ended = false;
  window.removeEventListener("popstate", moved);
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

/**
 * Nobody is logged in any more. Whoever was about to leave the page finds it again after logging in.
 * The page may be drawn once more before the login page is there, and then it does not ask any more,
 * because nothing on it belongs to anybody. The browser still comes back to it, until moveOn is called.
 */
export function stay() {
  ended = kept !== undefined && wanted !== 0; // with 0, another request was first, and the login page is there
}

/** The login page is there, or someone has logged in: nothing has to be held any longer. */
export function moveOn() {
  ended = false;
  if (wanted !== undefined) {
    wanted = 0; // the browser is still on its way back
  } else if (asking.size === 0) {
    letGo();
  }
}

/** The browser asks in its own words. */
const warn = (e: Event) => e.preventDefault();

/** Nothing can stop the back button, so this goes to the page again, and then asks. */
function moved() {
  const by = at() - kept!.at;
  if (by === 0 && wanted !== undefined) {
    const steps = ended ? 0 : wanted;
    wanted = undefined;
    if (asking.size === 0 && !ended) {
      letGo(); // nothing would be lost any more
    }
    if (steps !== 0) {
      leave(() => window.history.go(steps));
    }
    return;
  }
  // The drawer opens and closes over the page.
  if (wanted === undefined && window.location.pathname === kept!.path && (by === 0 || (by === 1 && drawerOpen()))) {
    kept!.state = window.history.state;
    window.dispatchEvent(new Event(changed));
    return;
  }
  wanted = by || -1; // entries from before an update have no number
  window.history.go(-wanted);
}

// The drawer with the folders is an entry in the history, so that the back button and the
// back gesture close it, and not the page below.

type DrawerState = { drawer?: true };

export const drawerOpen = () => (window.history.state as DrawerState | null)?.drawer === true;

export const useDrawer = () => usePageState<DrawerState>()?.drawer === true;

export function openDrawer() {
  if (!drawerOpen()) {
    window.history.pushState({ ...window.history.state, drawer: true, at: at() + 1 } satisfies DrawerState & Numbered, "");
    if (kept) {
      kept.state = window.history.state;
    }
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

function subscribe(changedPage: () => void) {
  // While a page asks, the browser comes back to it. It does not matter who hears of that first.
  const callback = () => !kept && !arrive && changedPage();
  window.addEventListener("popstate", callback);
  window.addEventListener(changed, changedPage);
  return () => {
    window.removeEventListener("popstate", callback);
    window.removeEventListener(changed, changedPage);
  };
}

export function usePath(): string {
  return useSyncExternalStore(subscribe, () => kept?.path ?? window.location.pathname);
}

/** What is after the "#". Only the link of an invitation has something there. */
export function useFragment(): string {
  return useSyncExternalStore(
    (changedPage) => {
      const end = subscribe(changedPage);
      window.addEventListener("hashchange", changedPage);
      return () => {
        end();
        window.removeEventListener("hashchange", changedPage);
      };
    },
    () => window.location.hash,
  );
}

/** What navigate stored with this page. It survives going back and reloading. */
export function usePageState<T>(): T | null {
  // As text, because React needs the same value until something changes.
  return JSON.parse(useSyncExternalStore(subscribe, () => JSON.stringify(withoutNumber(kept ? kept.state : window.history.state))));
}
