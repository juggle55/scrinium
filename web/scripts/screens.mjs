// Serves the pages with the made-up API, for tests and pictures in a real browser.

import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { createServer } from "vite";
import { fileURLToPath } from "node:url";
import { fakeApi } from "../src/dev/fakeApi.ts";
import { now } from "../src/dev/fakeData.ts";
import { slow } from "./chrome.mjs";

/** The clock of the page stands at the time of the made-up data, and goes on from there. */
const clock = `{
  const start = ${now} - Date.now();
  const Real = Date;
  window.Date = class extends Real {
    constructor(...args) { super(...(args.length ? args : [Real.now() + start])); }
    static now() { return Real.now() + start; }
  };
}`;

export async function serve() {
  /** By the name of the host: every page gets one, and so an API of its own. */
  const apis = new Map();
  /** What runs before the scripts of a page, by the same names, for a browser that cannot do that by itself. */
  const scripts = new Map();
  const server = await createServer({
    configFile: fileURLToPath(new URL("../vite.config.ts", import.meta.url)),
    root: fileURLToPath(new URL("..", import.meta.url)),
    logLevel: "error",
    // Not that of `make dev-web`. All packages are named, because finding another one later
    // would load the page again.
    cacheDir: "node_modules/.vite-screens",
    optimizeDeps: { include: ["react", "react/jsx-dev-runtime", "react/jsx-runtime", "react-dom", "react-dom/client", "@tanstack/react-query", "@tanstack/react-virtual"] },
    server: { port: 0, host: "127.0.0.1", strictPort: false, hmr: false, watch: null, proxy: {} },
    plugins: [
      {
        name: "fake-api",
        configureServer(server) {
          server.middlewares.use((req, res, next) => {
            const api = apis.get(req.headers.host.split(".")[0]);
            // Files that are gone, as after an update.
            if (api?.missing?.test(req.url)) {
              api.missed.push(req.url);
              res.writeHead(404).end();
              return;
            }
            api?.files.push(req.url);
            const script = scripts.get(req.headers.host.split(".")[0]);
            if (script && req.headers.accept?.includes("text/html") && !req.url.startsWith("/api/")) {
              const page = readFileSync(new URL("../index.html", import.meta.url), "utf8").replace("<head>", () => `<head><script>${script}</script>`);
              void server.transformIndexHtml(req.url, page).then((html) => res.setHeader("Content-Type", "text/html").end(html), next);
              return;
            }
            const answer = () => api?.handle(req, res) || next();
            if (slow && req.url.startsWith("/api/")) {
              setTimeout(answer, 50 + (createHash("sha256").update(`${slow} ${req.method} ${req.url}`).digest().readUInt16BE() % 400));
            } else {
              answer();
            }
          });
        },
      },
    ],
  });
  await server.listen();
  const { port } = new URL(server.resolvedUrls.local[0]);
  return {
    /** Opens a page with an API of its own. */
    async open(chrome, path, size, options = {}) {
      const { missing, ...others } = options;
      const api = Object.assign(fakeApi({ dark: size.dark, ...others }), { missing, missed: [], files: [] });
      const name = `page${apis.size + 1}`;
      apis.set(name, api);
      const before = clock + (size.before ?? "");
      if (chrome.writesScripts) {
        const language = JSON.stringify(size.language ?? "de-DE");
        scripts.set(name, `Object.defineProperties(navigator, { language: { value: ${language} }, languages: { value: [${language}] } });${before}`);
      }
      const page = await chrome.open({ ...size, before });
      await page.goto(`http://${name}.localhost:${port}${path}`);
      await page.until("document.querySelector('main, [role=main]') && document.fonts.status === 'loaded'");
      return { page, api };
    },
    close: () => server.close(),
  };
}
