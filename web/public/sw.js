// The service worker. It shows notifications, and a page when Scrinium cannot be
// reached. It never stores mail, events, contacts or answers of the
// API. The page itself is put into the cache by web/src/install.ts, in the user's language.

const cacheName = "scrinium-offline";

// A new version replaces the old one at once. Nothing depends on the old one.
self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (event) => event.waitUntil(self.clients.claim()));

self.addEventListener("fetch", (event) => {
  const { request } = event;
  // Everything else goes to the server as if there were no service worker:
  // event streams, uploads, downloads and the original of a message.
  if (request.mode === "navigate" && !new URL(request.url).pathname.startsWith("/api/")) {
    event.respondWith(load(request));
  }
});

async function load(request) {
  let response;
  try {
    response = await fetch(request);
    // What a proxy says while Scrinium is not running.
    if (![502, 503, 504].includes(response.status)) {
      return response;
    }
  } catch {
    // No network, or no server.
  }
  const cache = await caches.open(cacheName);
  return (await cache.match("/offline")) ?? response ?? Response.error();
}

// The server has written the text, see internal/push. Browsers take the
// permission away if a message does not become a notification, so there is always
// one, even if the message is unreadable.
self.addEventListener("push", (event) => {
  let message = {};
  try {
    message = event.data.json() ?? {};
  } catch {
    // Shows the name only.
  }
  const { title, body, path, tag, lang, unread } = message;
  event.waitUntil(
    Promise.all([
      self.registration.showNotification(title || "Scrinium", { body, tag, lang, icon: "/icon-192.png", data: { path } }),
      showUnread(unread),
    ]),
  );
});

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  event.waitUntil(open(event.notification.data?.path ?? "/"));
});

/** The number on the icon. Not every browser has one, and nothing depends on it. */
async function showUnread(unread) {
  if (typeof unread === "number") {
    try {
      await self.navigator.setAppBadge?.(unread);
    } catch {
      // Not allowed, or not installed.
    }
  }
}

/** Opens a path in a window that is there already, or in a new one. */
async function open(path) {
  const windows = await self.clients.matchAll({ type: "window" });
  const page = windows.find((w) => w.focused) ?? windows[0];
  if (!page) {
    return self.clients.openWindow(path);
  }
  page.postMessage({ open: path }); // web/src/install.ts
  return page.focus();
}
