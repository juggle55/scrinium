import { readdirSync, readFileSync } from "node:fs";
import { mergeConfig, type Plugin } from "vite";
import usual from "./vite.config.ts";

// The demo: the same pages, but the made-up API of the tests answers in the browser. The result in dist-demo/
// is nothing but files, for any host of static pages. See docs/demo.md.

const read = (path: string) => readFileSync(new URL(path, import.meta.url), "utf8");

/** What the made-up API reads from the disk, by the beginning of its name: Vite can add a hash to it. */
const files = {
  sample: read("src/dev/sample.json"),
  madeUp: read("src/dev/madeUp.json"),
  en: read("locales/en.json"),
  de: read("locales/de.json"),
};

/** For the page about Scrinium: the newest version in the changelog, and the number of the last migration. */
const version = /^## (v\S+)/m.exec(read("../CHANGELOG.md"))![1];
const schema = Math.max(...readdirSync(new URL("../internal/db/migrations", import.meta.url)).map((name) => parseInt(name)));

const demo: Plugin = {
  name: "demo",
  enforce: "pre",
  resolveId: (id) => (id === "node:fs" ? "\0demo-files" : undefined),
  load: (id) =>
    id === "\0demo-files"
      ? `const files = ${JSON.stringify(files)};
export const readFileSync = (url) => files[/([a-zA-Z]+)[^/]*$/.exec(url.pathname)[1]];`
      : undefined,
  transformIndexHtml: {
    order: "pre",
    handler: (html) => html.replace("/src/main.tsx", "/src/dev/demo.ts").replace("<title>Scrinium</title>", "<title>Scrinium: demo</title>"),
  },
  generateBundle() {
    // Links to attachments do not ask the made-up API, because the browser opens them by itself.
    this.emitFile({ type: "asset", fileName: "demo-file.txt", source: "In the demo, attachments are empty.\n" });
    this.emitFile({ type: "asset", fileName: "_redirects", source: "/api/* /demo-file.txt 200\n" });
  },
};

export default mergeConfig(usual, {
  plugins: [demo],
  define: { "import.meta.env.VITE_DEMO_VERSION": JSON.stringify(version), "import.meta.env.VITE_DEMO_SCHEMA": JSON.stringify(String(schema)) },
  build: { outDir: "dist-demo", emptyOutDir: true },
});
