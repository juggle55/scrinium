import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import vm from "node:vm";
import { installWay, offlinePage, scriptOf } from "./install.ts";
import { addLanguage, setLanguage } from "./i18n/index.ts";

const agents = {
  iphone: "Mozilla/5.0 (iPhone; CPU iPhone OS 18_4 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.4 Mobile/15E148 Safari/604.1",
  mac: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.4 Safari/605.1.15",
  macChrome: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36",
  android: "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Mobile Safari/537.36",
  firefox: "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0",
  firefoxAndroid: "Mozilla/5.0 (Android 15; Mobile; rv:140.0) Gecko/140.0 Firefox/140.0",
};

test("every device gets its own way to install", () => {
  const plain = { standalone: false, secure: true, offered: false, touchPoints: 0 };
  for (const [agent, more, want] of [
    ["iphone", {}, "ios"],
    ["mac", { touchPoints: 5 }, "ios"], // an iPad
    ["mac", {}, "macSafari"],
    ["macChrome", {}, "menu"],
    ["macChrome", { offered: true }, "button"],
    ["android", { offered: true }, "button"],
    ["android", {}, "menu"],
    ["firefox", {}, "firefox"],
    ["firefoxAndroid", {}, "firefoxAndroid"],
    ["iphone", { secure: false }, "insecure"],
    ["iphone", { standalone: true }, "installed"],
  ] as const) {
    assert.equal(installWay({ ...plain, ...more, userAgent: agents[agent] }), want, `${agent} ${JSON.stringify(more)}`);
  }
});

test("the page for being offline is in the language of the user", () => {
  const look = { mode: "system" as const, light: (token: string) => `light-${token}`, dark: (token: string) => `dark-${token}`, font: "/assets/font.woff2" };
  addLanguage("de", JSON.parse(readFileSync("locales/de.json", "utf8")));
  setLanguage("de", []);
  assert.match(offlinePage(look), /<html lang="de">[\s\S]*nicht erreichbar[\s\S]*<a href="">/);
  setLanguage("en", []);
  assert.match(offlinePage(look), /<html lang="en">[\s\S]*be reached/);
  assert.doesNotMatch(offlinePage(look), /<script/);
  assert.match(offlinePage(look), /color-scheme: light dark[\s\S]*background: light-dark\(light-surface-list, dark-surface-list\)/);
  assert.match(offlinePage({ ...look, mode: "dark" }), /color-scheme: dark }/);
});

test("a version is recognised by its script", () => {
  assert.equal(scriptOf('<script type="module" crossorigin src="/assets/index-a1.js"></script>'), "/assets/index-a1.js");
  assert.equal(scriptOf('<script type="module" src="/src/main.tsx"></script>'), undefined);
});

/** Runs sw.js with a server that answers like this. Returns the body, or null if the worker stays out of it. */
async function visit(path: string, mode: string, answer: () => Promise<Response>, cached = true) {
  const handlers: Record<string, (event: unknown) => void> = {};
  const opened: string[] = [];
  vm.runInNewContext(readFileSync(new URL("../public/sw.js", import.meta.url), "utf8"), {
    URL,
    Response,
    fetch: answer,
    self: { addEventListener: (name: string, handle: (event: unknown) => void) => (handlers[name] = handle) },
    // Only reading: a call of put or add would fail.
    caches: { open: async (name: string) => (opened.push(name), { match: async () => (cached ? new Response("offline") : undefined) }) },
  });
  const results: Promise<Response>[] = [];
  handlers.fetch({ request: { url: `https://mail.test${path}`, mode }, respondWith: (r: Promise<Response>) => results.push(r) });
  return results.length > 0 ? { response: await results[0], opened } : null;
}

test("the service worker steps in only if a page cannot be loaded", async () => {
  const ok = async () => new Response("app");
  const status = (code: number) => async () => new Response("proxy", { status: code });
  const down = async () => Promise.reject(new TypeError("Failed to fetch"));

  for (const [path, mode, answer, want] of [
    ["/", "navigate", ok, "app"],
    ["/", "navigate", down, "offline"],
    ["/calendar/week", "navigate", down, "offline"],
    ["/", "navigate", status(502), "offline"],
    ["/", "navigate", status(504), "offline"],
    ["/x.png", "navigate", status(404), "proxy"],
    ["/api/v1/messages/1/source", "navigate", down, null],
    ["/api/v1/events", "cors", down, null],
    ["/api/v1/me", "cors", ok, null],
    ["/assets/index-a1.js", "no-cors", down, null],
  ] as const) {
    const got = await visit(path, mode, answer);
    assert.equal(got && (await got.response.text()), want, `${mode} ${path}`);
    if (want !== "offline") {
      assert.deepEqual(got?.opened ?? [], [], "the cache is not touched");
    }
  }
  // Without the page, the browser shows what it would have shown anyway.
  assert.equal(await (await visit("/", "navigate", status(503), false))!.response.text(), "proxy");
  assert.equal((await visit("/", "navigate", down, false))!.response.type, "error");
});

type Window = { focused: boolean; name: string };

/** Runs sw.js, sends it an event, and returns what it did. */
async function dispatch(name: string, event: object, windows: Window[] = [], badge: "works" | "refused" = "works") {
  const handlers: Record<string, (event: unknown) => void> = {};
  const did: unknown[] = [];
  const jobs: Promise<unknown>[] = [];
  const list = windows.map((w) => ({
    ...w,
    postMessage: (message: { open: string }) => did.push(`${w.name} opens ${message.open}`),
    focus: async () => did.push(`${w.name} focused`),
  }));
  vm.runInNewContext(readFileSync(new URL("../public/sw.js", import.meta.url), "utf8"), {
    self: {
      addEventListener: (name: string, handle: (event: unknown) => void) => (handlers[name] = handle),
      registration: { showNotification: async (title: string, { body, tag, data }: { body?: string; tag?: string; data: { path?: string } }) => did.push([title, body, tag, data.path].join("|")) },
      navigator: badge && { setAppBadge: async (n: number) => (badge === "refused" ? Promise.reject(new Error()) : did.push(`badge ${n}`)) },
      clients: { matchAll: async () => list, openWindow: async (path: string) => did.push(`new window ${path}`) },
    },
  });
  handlers[name]({ ...event, waitUntil: (job: Promise<unknown>) => jobs.push(job) });
  await Promise.all(jobs);
  return did.join(", ");
}

test("every push message becomes a notification", async () => {
  const push = (json: () => unknown) => dispatch("push", { data: { json } });
  assert.equal(await push(() => ({ title: "Ada", body: "Lunch?", path: "/m/7", tag: "mail-7" })), "Ada|Lunch?|mail-7|/m/7");
  assert.equal(await push(() => JSON.parse("{")), "Scrinium|||");
  assert.equal(await push(() => null), "Scrinium|||");
  assert.equal(await dispatch("push", { data: null }), "Scrinium|||");
});

test("a click opens the message in a window that is there, or in a new one", async () => {
  const notification = { close: () => undefined, data: { path: "/m/7" } };
  const click = (windows: Window[]) => dispatch("notificationclick", { notification }, windows);
  assert.equal(await click([]), "new window /m/7");
  assert.equal(await click([{ focused: false, name: "a" }, { focused: true, name: "b" }]), "b opens /m/7, b focused");
  assert.equal(await click([{ focused: false, name: "a" }]), "a opens /m/7, a focused");
});

test("the number on the icon comes with a notification, if the browser has one", async () => {
  const push = (unread: unknown, badge?: "refused") => dispatch("push", { data: { json: () => ({ title: "Ada", unread }) } }, [], badge);
  assert.equal(await push(3), "Ada|||, badge 3");
  assert.equal(await push(0), "Ada|||, badge 0");
  assert.equal(await push(undefined), "Ada|||");
  assert.equal(await push(3, "refused"), "Ada|||");
});
