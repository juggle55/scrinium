# 22 · Installable app

Scrinium can be added to the home screen of a phone or the dock of a computer and
opens there like an app. Tasks 23 and 24 need this: on an iPhone, only installed web
apps can show notifications.

Read "Security" in `docs/architecture.md` first, and `spa` and `securityHeaders` in
`internal/server/server.go`.

## Facts

- **HTTPS is required** for service workers and notifications, apart from `localhost`. An
  address like `http://192.168.1.10` does not count. Scrinium needs TLS already for its
  session cookie, so this changes nothing for a normal installation.
- **Chrome** wants a name, icons of 192 and 512 pixels, `start_url` and `display`. Its page
  about this names no service worker.
- **iPhone and iPad** (16.4 and later): `display` has to be `standalone` or `fullscreen`. If
  there is an `apple-touch-icon`, it wins over the icons of the manifest.

## Icons and manifest

- The user has made icons and a manifest. They were in `public/` at the top of the
  repository when this was written. Move them to `web/public/`, where Vite finds them;
  replace the old `favicon.svg`. If they are missing, ask.
- Add to the manifest: `id`, `lang`, `scope`, and an icon with the purpose `maskable`. The
  existing ones have round corners, and Android would cut them a second time. Make it
  from `icon.svg`, with the background up to the edges.
- Link everything in `index.html`, with `theme-color` for light and dark.
- The server has to send the manifest as `application/manifest+json`, and icons with a
  cache time. Unknown paths still get `index.html`, so test that a missing icon does not.

## Installing

- A section "App" in the settings says how to install it on this device:
  - where the browser offers it (`beforeinstallprompt`), a button;
  - on iPhone and iPad, the steps in Safari in words;
  - without HTTPS, that it does not work and why.
- If Scrinium already runs as an app, the section says so. Nothing pops up by itself.

## In the app

- There is no address bar and no back button on an iPhone: check that every page has a
  way back, also from an opened attachment, the original of a message and the sign-in
  with Google or Microsoft.
- Leave room for the notch and the bar at the bottom (`env(safe-area-inset-…)`).
- External links open in the browser. Links to Scrinium stay in the app.
- After an update of the server, the app must not go on with old files. `index.html` is
  not cached; say when a new version is there and offer to load it. Never reload by
  itself: a draft may be open.

## Service worker

- It is small, has no dependencies, and is served from `/sw.js` with `no-cache`.
- It caches nothing but one page: "Scrinium cannot be reached", with a button to try
  again, in the user's language.
- **Never cache mail, events, contacts or answers of the API.** After logging out, nothing
  of a user is left in the browser.
- It must not touch requests to `/api/`: they include event streams and large
  uploads.
- The CSP stays as strict as it is.
- Someone who removes the app or switches back to an older Scrinium must not be stuck
  with an old service worker. Test it.

## Out of scope

Reading or writing offline, notifications (task 23), a share target, shortcuts in the
icon's menu, apps from a store.

## New dependencies allowed

None. No Workbox and no Vite plugin.

## Tests

- Manifest and icons: types, sizes, cache headers, and that the files named exist.
- The service worker answers only for page loads, and only if the server cannot be
  reached.
- An update while a draft is open loses nothing.
- Manual test in the browser in English and German: Chromium here, installed and not.
  iPhone, Android, Safari and Firefox go under "Not verified", with a checklist for
  the user: install, open, open an attachment and come back, turn off the network.
