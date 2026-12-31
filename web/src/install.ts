// Scrinium as an app on the home screen: installing, the page for when the
// server cannot be reached, and new versions. See also web/public/sw.js.

import { escapeHtml } from "./frame.ts";
import { language, t } from "./i18n/index.ts";
import { followLink, navigate } from "./router.ts";
import { createStore } from "./store.ts";
import type { Look } from "./look.ts";
import type { Token } from "./themes/tokens.ts";

/** Chromium's offer to install the page. TypeScript does not know it. */
type InstallPrompt = Event & { prompt: () => Promise<unknown> };

/** The offer, as long as there is one. */
export const installPrompt = createStore<InstallPrompt | null>(null);

/** Whether the server has a newer frontend than the one that is running. */
export const newVersion = createStore(false);

/** Whether a provider has just sent the browser back. Without the accounts, the sign-in was started before the areas had addresses. */
export const isReturn = ({ pathname, search }: { pathname: string; search: string }) => /^\/settings(\/accounts)?\/?$/.test(pathname) && search === "?signin";

type Button = keyof typeof t.notifications.didNotWork;

/** The button of a notification that did not work, until the page has said so. That needs a login, and the language of the user. */
export const failedButton = createStore<Button | undefined>(undefined);

/** The same, if a link is about one. */
export function failedAction(link: string): Button | undefined {
  const failed = new URLSearchParams(link.split("?")[1]).get("failed");
  return failed === "archive" || failed === "seen" || failed === "later" ? failed : undefined;
}

/** The same for this time. The address says it only until startApp has cleaned it up, which is before the settings are loaded. */
export let returned = false;

/** Once, before anything is rendered: browsers make the offer early. */
export function startApp() {
  const { pathname, search } = window.location;
  returned = isReturn(window.location);
  if (returned) {
    navigate("/settings/accounts", { replace: true, state: {} }); // what is after the "?" goes away, too
  }
  if (failedAction(search)) {
    navigate(pathname, { replace: true, state: {} });
    failedButton.set(failedAction(search));
  }
  if (pathname.startsWith("/calendar/") && search) {
    navigate(pathname, { replace: true, state: {} }); // closing the event leads here
    followLink(pathname + search);
  }
  window.addEventListener("beforeinstallprompt", (e) => {
    e.preventDefault(); // the button in the settings is enough
    installPrompt.set(e as InstallPrompt);
  });
  window.addEventListener("appinstalled", () => installPrompt.set(null));
  // Vite's server changes all the time. Without HTTPS, there is no such thing.
  if (import.meta.env.PROD && "serviceWorker" in navigator) {
    // After a click on a notification, while this window is open.
    navigator.serviceWorker.addEventListener("message", (e: MessageEvent<{ open?: string }>) => {
      if (e.data.open?.startsWith("/")) {
        followLink(e.data.open);
        failedButton.set(failedAction(e.data.open));
      }
    });
    navigator.serviceWorker.register("/sw.js").catch((err: unknown) => console.warn("no service worker:", err));
  }
}

type Colors = (token: Token) => string;
/** How the page for being offline looks: as the app did the last time. */
type OfflineLook = { mode: Look["mode"]; light: Colors; dark: Colors; font: string };

/**
 * The page the service worker shows. It has no script, so the button is a link to the
 * same address, and the colours are written into it. The font comes from what the
 * browser still has.
 */
export function offlinePage({ mode, light, dark, font }: OfflineLook) {
  const color = (token: Token) => `light-dark(${light(token)}, ${dark(token)})`;
  return `<!doctype html><html lang="${language}"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Scrinium</title>
<style>
@font-face { font-family: Inter; src: url("${font}") format("woff2"); font-weight: 100 900 }
:root { color-scheme: ${mode === "system" ? "light dark" : mode} }
body { min-height: 100vh; margin: 0; display: grid; place-content: center; justify-items: center; gap: 16px; padding: 24px; box-sizing: border-box; font: 16px/1.5 Inter, system-ui, sans-serif; text-align: center; background: ${color("surface-list")}; color: ${color("text")} }
h1 { font-size: 18px; margin: 0 } p { margin: 0; max-width: 28rem }
a { padding: 8px 16px; border-radius: 10px; background: ${color("accent")}; color: ${color("on-accent")}; text-decoration: none; font-weight: 500 }
</style></head><body><h1>${escapeHtml(t.app.offlineTitle)}</h1><p>${escapeHtml(t.app.offline)}</p><a href="">${escapeHtml(t.app.tryAgain)}</a></body></html>`;
}

let saved = "";

/** Keeps that page ready in the language and the colours in use. It is all that is ever stored. */
export async function saveOfflinePage(look: OfflineLook) {
  const page = offlinePage(look);
  if (saved === page || !("caches" in window)) {
    return;
  }
  saved = page;
  const headers = {
    "Content-Type": "text/html; charset=utf-8",
    "Content-Security-Policy": "default-src 'none'; style-src 'unsafe-inline'; font-src 'self'; base-uri 'none'; frame-ancestors 'none'",
  };
  try {
    const cache = await caches.open("scrinium-offline"); // the name is in sw.js, too
    await cache.put("/offline", new Response(page, { headers }));
  } catch (err) {
    console.warn("no page for being offline:", err); // private windows, full disks
  }
}

/** The file Vite built the frontend into. It has a new name in every version. */
export const scriptOf = (html: string) => /<script[^>]* src="(\/assets\/[^"]+)"/.exec(html)?.[1];

/** Looks whether the server was updated. A restart ends the event stream, so its start is the time to ask. */
export async function checkVersion() {
  const running = document.querySelector<HTMLScriptElement>('script[src^="/assets/"]')?.getAttribute("src");
  if (!running || newVersion.get()) {
    return;
  }
  try {
    const response = await fetch("/", { cache: "no-cache" });
    const current = response.ok ? scriptOf(await response.text()) : undefined;
    newVersion.set(!!current && current !== running);
  } catch {
    // Asked again with the next connection.
  }
}

type InstallWay = "installed" | "insecure" | "button" | "ios" | "macSafari" | "firefox" | "firefoxAndroid" | "menu";

type Device = { standalone: boolean; secure: boolean; offered: boolean; userAgent: string; touchPoints: number };

/** How Scrinium gets onto this device. */
export function installWay({ standalone, secure, offered, userAgent: ua, touchPoints }: Device): InstallWay {
  if (standalone) {
    return "installed";
  }
  if (!secure) {
    return "insecure";
  }
  if (offered) {
    return "button";
  }
  // An iPad says that it is a Mac, but no Mac has a touchscreen.
  if (/iPhone|iPad|iPod/.test(ua) || (/Macintosh/.test(ua) && touchPoints > 1)) {
    return "ios";
  }
  if (/Firefox\//.test(ua)) {
    return /Android/.test(ua) ? "firefoxAndroid" : "firefox";
  }
  return /Macintosh/.test(ua) && /Safari\//.test(ua) && !/Chrom/.test(ua) ? "macSafari" : "menu";
}

export const thisDevice = (offered: boolean): Device => ({
  standalone:
    window.matchMedia("(display-mode: standalone)").matches || (navigator as { standalone?: boolean }).standalone === true,
  secure: window.isSecureContext,
  offered,
  userAgent: navigator.userAgent,
  touchPoints: navigator.maxTouchPoints,
});
