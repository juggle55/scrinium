# The demo

The demo is Scrinium without a server: the same pages, and the made-up API of the tests (`web/src/dev/fakeApi.ts`) answers in the browser. So it needs no mail server and no
passwords, nobody can send spam with it, and every visitor has a copy of their own that is as before after a reload.

```sh
make demo   # writes web/dist-demo
```

## Publishing it

The result is nothing but files, so any host of static pages will do. It has to be at the top of a domain, such as `demo.example.org`: Scrinium does not work in a folder, such as
`example.github.io/scrinium/`. Addresses such as `/calendar` have to lead to `index.html`.

[Ours](https://scrinium-demo.alphamania.workers.dev) is at Cloudflare, as a Worker that has only files. Under "Workers & Pages", choose "Create application", connect this repository and enter:

| | |
|---|---|
| Project name | `scrinium-demo` |
| Build command | `npm run build:demo` |
| Deploy command | `npx wrangler deploy` |
| Preview builds | off, or every branch is built |
| Path, under "Advanced settings" | `web` |
| Variable, in the same place | `NODE_VERSION` = `24` |

`web/wrangler.jsonc` says the rest: where the files are, and that all other addresses lead to `index.html`. The project has to have the name that is in there. Cloudflare builds the demo again after every push to `main`.

`web/scripts/demo.test.mjs` builds the demo and looks at it in Chrome with every `make test`, because the made-up API changes with the tests of the app. What visitors see first is in
`web/locales` under `demo`.

## What is different

- It is always 24 December 2026, because the made-up data belongs to that day: nine in the morning in Berlin, and another time of day elsewhere.
- Attachments of messages are empty.
- The made-up API knows only as much as the tests ask for. What it does not know says so, or does nothing.
