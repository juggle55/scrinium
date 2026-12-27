// Serves the pages with the made-up API, for tests and pictures in a real browser.

import { createHash } from "node:crypto";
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
            const answer = () => apis.get(req.headers.host.split(".")[0])?.handle(req, res) || next();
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
      const api = fakeApi({ dark: size.dark, ...options });
      const name = `page${apis.size + 1}`;
      apis.set(name, api);
      const page = await chrome.open({ ...size, before: clock + (size.before ?? "") });
      await page.goto(`http://${name}.localhost:${port}${path}`);
      await page.until("document.querySelector('main, [role=main]') && document.fonts.status === 'loaded'");
      return { page, api };
    },
    close: () => server.close(),
  };
}
