import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import vm from "node:vm";
import { failedAction, installWay, offlinePage, scriptOf } from "./install.ts";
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

type Answer = { status: number; body?: unknown } | "no network";
type Setting = { windows?: Window[]; badge?: "works" | "refused"; answer?: Answer; /** openWindow comes too late. */ late?: boolean };

/** Runs sw.js, sends it an event, and returns what it did. */
async function dispatch(name: string, event: object, { windows = [], badge = "works", answer, late = false }: Setting = {}) {
  const handlers: Record<string, (event: unknown) => void> = {};
  const did: unknown[] = [];
  const jobs: Promise<unknown>[] = [];
  const list = windows.map((w) => ({
    ...w,
    postMessage: (message: { open: string }) => did.push(`${w.name} opens ${message.open}`),
    focus: async () => did.push(`${w.name} focused`),
  }));
  const show = async (title: string, { body, tag, data, actions = [], renotify }: { body?: string; tag?: string; data: { path?: string }; actions?: { title: string }[]; renotify?: boolean }) =>
    did.push([title, body, tag, data.path, ...actions.map((a) => `[${a.title}]`), ...(renotify ? ["again"] : [])].join("|"));
  vm.runInNewContext(readFileSync(new URL("../public/sw.js", import.meta.url), "utf8"), {
    self: {
      addEventListener: (name: string, handle: (event: unknown) => void) => (handlers[name] = handle),
      registration: { showNotification: show },
      navigator: badge && { setAppBadge: async (n: number) => (badge === "refused" ? Promise.reject(new Error()) : did.push(`badge ${n}`)) },
      clients: { matchAll: async () => list, openWindow: async (path: string) => (late ? Promise.reject(new Error("no click")) : did.push(`new window ${path}`)) },
    },
    fetch: async (path: string, { method, body, headers }: { method: string; body: string; headers: Record<string, string> }) => {
      did.push(`${method} ${path} ${body}`);
      assert.equal(headers["Content-Type"], "application/json");
      if (!answer || answer === "no network") {
        throw new TypeError("no network");
      }
      return { ok: answer.status < 300, json: async () => answer.body };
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
  const click = (windows: Window[]) => dispatch("notificationclick", { notification }, { windows });
  assert.equal(await click([]), "new window /m/7");
  assert.equal(await click([{ focused: false, name: "a" }, { focused: true, name: "b" }]), "b opens /m/7, b focused");
  assert.equal(await click([{ focused: false, name: "a" }]), "a opens /m/7, a focused");
});

test("the number on the icon comes with a notification, if the browser has one", async () => {
  const push = (unread: unknown, badge?: "refused") => dispatch("push", { data: { json: () => ({ title: "Ada", unread }) } }, { badge });
  assert.equal(await push(3), "Ada|||, badge 3");
  assert.equal(await push(0), "Ada|||, badge 0");
  assert.equal(await push(undefined), "Ada|||");
  assert.equal(await push(3, "refused"), "Ada|||");
});

const message = { path: "/m/7", messages: [7], mailbox: 3, title: "Ada", failed: "That did not work." };
const press = (action: string, setting: Setting, data: object = message) => dispatch("notificationclick", { action, notification: { close: () => undefined, data } }, setting);

test("a notification has the buttons that the server names, and one that comes again says so", async () => {
  const actions = [{ action: "archive", title: "Archive" }, { action: "seen", title: "Mark as read" }];
  const push = (more: object) => dispatch("push", { data: { json: () => ({ title: "Ada", body: "Hi", path: "/m/7", tag: "mail-7", ...more }) } });
  assert.equal(await push({ actions }), "Ada|Hi|mail-7|/m/7|[Archive]|[Mark as read]");
  assert.equal(await push({ again: true }), "Ada|Hi|mail-7|/m/7|again");
  assert.equal(await push({ again: true, tag: undefined }), "Ada|Hi||/m/7"); // browsers refuse that without a tag
});

test("the buttons of a notification ask the server, and open nothing", async () => {
  assert.equal(await press("archive", { answer: { status: 200, body: { unread: 2 } } }), 'POST /api/v1/notifications/messages {"messages":[7],"mailbox":3,"action":"archive"}, badge 2');
  assert.equal(await press("seen", { answer: { status: 200, body: {} } }), 'POST /api/v1/notifications/messages {"messages":[7],"mailbox":3,"action":"seen"}');
  assert.equal(await press("later", { answer: { status: 204 } }, { path: "/calendar/list/2026-12-24?event=5", mark: "ab" }), 'POST /api/v1/notifications/again {"mark":"ab"}');
});

test("a button that does not work opens the message, and never does nothing", async () => {
  const asked = 'POST /api/v1/notifications/messages {"messages":[7],"mailbox":3,"action":"archive"}, ';
  for (const answer of [{ status: 401 }, { status: 502 }, "no network"] as const) {
    assert.equal(await press("archive", { answer }), `${asked}new window /m/7?failed=archive`);
    assert.equal(await press("archive", { answer, windows: [{ focused: true, name: "a" }] }), `${asked}a opens /m/7?failed=archive, a focused`);
    assert.equal(await press("archive", { answer, late: true }), `${asked}Ada|That did not work.||/m/7`);
  }
  assert.match(await press("later", { answer: { status: 404 } }, { path: "/calendar/list/2026-12-24?event=5", mark: "ab" }), /new window \/calendar\/list\/2026-12-24\?event=5&failed=later$/);
});

test("the page knows from a link which button did not work", () => {
  assert.deepEqual(["/m/7", "/m/7?failed=seen", "/calendar/list/2026-12-24?event=5&key=&failed=later", "/m/7?failed=toString", "?failed=archive"].map(failedAction), [undefined, "seen", "later", undefined, "archive"]);
});

test("the service worker uses addresses that the API has", () => {
  const client = readFileSync(new URL("./apiClient.ts", import.meta.url), "utf8");
  const used = [...readFileSync(new URL("../public/sw.js", import.meta.url), "utf8").matchAll(/"(\/api\/v1\/[^"]+)"/g)].map((m) => m[1]);
  assert.equal(used.length, 2);
  used.forEach((path) => assert.ok(client.includes(`"POST", "${path}"`), path));
});
