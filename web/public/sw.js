// The service worker. It shows a page when Scrinium cannot be reached, and does
// nothing else: it never stores mail, events, contacts or answers of the API.
// The page itself is put into the cache by web/src/install.ts, in the user's language.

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
