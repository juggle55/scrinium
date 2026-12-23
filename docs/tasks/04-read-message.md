# 04 · Reading a message

Open a message: fetch it from IMAP, parse it, and show it safely. Mail is
hostile input; treat every byte as such.

## Behaviour

- `GET /api/v1/messages/{id}` returns headers (from, to, cc, date, subject),
  the plain-text part, a **sanitized** HTML part if there is one, and the
  list of attachments (name, type, size, part id).
- The body is fetched with `BODY.PEEK[]` and parsed with `go-message`
  (import `go-message/charset` for legacy charsets). It is **not** stored in
  SQLite. An in-memory LRU cache of recently opened, parsed messages is fine
  (cap by total size, e.g. 50 MB).
- Opening a message marks it `\Seen` on the server (then in the cache), unless
  the user turned that off in the settings.
- Fill `messages.snippet` (first ~200 characters of the text) when a message
  is opened, and while backfilling if it is cheap.

## Safety

- **Sanitize on the server** with `bluemonday`: no scripts, event handlers,
  forms, iframes, objects, `<base>`, `<meta http-equiv>`, `javascript:` or
  `data:` URLs except inline images. Keep layout HTML and inline styles,
  but strip CSS that can load resources (`url()`, `@import`).
- **Render in the browser** inside an `<iframe sandbox>` using `srcdoc`,
  **without** `allow-scripts` and **without** `allow-same-origin`, with its own
  CSP (`default-src 'none'; img-src data: <own origin>; style-src 'unsafe-inline'`).
  Links open in a new tab with `rel="noopener noreferrer"`.
- **Remote images are blocked by default.** Replace their URLs with a
  placeholder and show "This message has remote images – load them". Loading
  them goes through a server-side proxy endpoint with size and type limits, so
  the browser never contacts the tracker directly. Remembering senders comes
  later.
- **Inline images** (`cid:`) and attachments are served from
  `GET /api/v1/messages/{id}/parts/{part}` with `Content-Disposition:
  attachment` (inline only for safe image types), `X-Content-Type-Options:
  nosniff` and the type the server determined, never the one the mail claims
  for HTML or scripts.

## Frontend

Reading pane next to the list (three-pane layout), with headers, the
sandboxed body, attachments with download, a "show plain text" switch, and
keyboard navigation between messages (j/k).

## Out of scope

Quoted-text folding, S/MIME and PGP, "show original", per-sender image
allowlist, printing.

## New dependencies allowed

`github.com/microcosm-cc/bluemonday`.

## Tests

- A folder of test messages under `internal/mail/mime/testdata`: plain text,
  HTML only, multipart/alternative, nested multipart with attachments, inline
  images, ISO-8859-1 and Windows-1252, broken MIME, a message full of XSS
  attempts and tracking pixels. Golden-file tests for parse and sanitize
  output.
- A test that the sanitized HTML of the XSS message contains no script,
  event handler or remote URL.
