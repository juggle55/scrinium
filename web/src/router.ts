import { useSyncExternalStore } from "react";

// The few pages we have do not justify a router package. The server answers
// every unknown path with index.html, so these URLs survive a reload.

const changed = "scrinium:navigate";

/** With replace, the back button skips the page we come from. */
export function navigate(path: string, { replace = false } = {}) {
  if (path !== window.location.pathname) {
    if (replace) {
      window.history.replaceState(null, "", path);
    } else {
      window.history.pushState(null, "", path);
    }
    window.dispatchEvent(new Event(changed));
  }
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
