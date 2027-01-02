# The demo

The demo is Scrinium without a server: the same pages, and the made-up API of the tests (`web/src/dev/fakeApi.ts`) answers in the browser. So it needs no mail server and no
passwords, nobody can send spam with it, and every visitor has a copy of their own that is as before after a reload.

```sh
make demo   # writes web/dist-demo
```

## Publishing it

The result is nothing but files, so any host of static pages will do. It has to be at the top of a domain, such as `demo.example.org`: Scrinium does not work in a folder, such as
`example.github.io/scrinium/`. Addresses such as `/calendar` have to lead to `index.html`.

With Cloudflare Pages, which does the latter by itself, connect this repository and enter:

| | |
|---|---|
| Production branch | `main` |
| Root directory | `web` |
| Build command | `npm run build:demo` |
| Build output directory | `dist-demo` |
| Environment variable | `NODE_VERSION` = `24` |

It builds the demo again after every push. Then put its address into the [README](../README.md), where a comment waits for it.

`web/scripts/demo.test.mjs` builds the demo and looks at it in Chrome with every `make test`, because the made-up API changes with the tests of the app. What visitors see first is in
`web/locales` under `demo`.

## What is different

- It is always 24 December 2026, because the made-up data belongs to that day: nine in the morning in Berlin, and another time of day elsewhere.
- Attachments of messages are empty.
- The made-up API knows only as much as the tests ask for. What it does not know says so, or does nothing.
