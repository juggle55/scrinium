// Drives the real Safari, for the same tests as Chrome: this has the functions of chrome.mjs that Apple's safaridriver
// can do. It only runs on a Mac, after `sudo safaridriver --enable`. There is one window at a time, so tests wait for each other.

import { spawn } from "node:child_process";
import { createServer } from "node:net";
import { Unable } from "./otherBrowsers.mjs";
import { onMac, seen } from "./seen.mjs";

/** How long something may take before a test gives up. */
const patience = Number(process.env.PATIENCE ?? 30_000);

const wanted = { browserName: "safari" };

/** What WebDriver calls the keys that write nothing. */
const special = { Backspace: "\uE003", Tab: "\uE004", Enter: "\uE007", Escape: "\uE00C", PageUp: "\uE00E", PageDown: "\uE00F", End: "\uE010", Home: "\uE011", ArrowLeft: "\uE012", ArrowUp: "\uE013", ArrowRight: "\uE014", ArrowDown: "\uE015", Delete: "\uE017" };
const shiftKey = "\uE008";
const controlKey = "\uE009";

const freePort = () =>
  new Promise((resolve) => {
    const probe = createServer().listen(0, "127.0.0.1", () => {
      const { port } = probe.address();
      probe.close(() => resolve(port));
    });
  });

export class Safari {
  /** It cannot run a script before those of the page, so screens.mjs writes it into the page. */
  writesScripts = true;
  #driver;
  #address;
  /** Until the window that is open has gone. */
  #busy = Promise.resolve();

  static async start() {
    const safari = new Safari();
    const port = await freePort();
    safari.#address = `http://127.0.0.1:${port}`;
    safari.#driver = spawn("safaridriver", ["--port", String(port)], { stdio: "ignore" });
    const failed = new Promise((_, reject) => safari.#driver.once("error", reject));
    process.once("exit", () => safari.#driver.kill());
    const end = Date.now() + patience;
    while (!(await Promise.race([fetch(`${safari.#address}/status`).then((r) => r.ok, () => false), failed]))) {
      if (Date.now() > end) {
        throw new Error("safaridriver does not answer");
      }
      await new Promise((resolve) => setTimeout(resolve, 100));
    }
    return safari;
  }

  async send(method, path, body) {
    const response = await fetch(this.#address + path, {
      method,
      headers: { "Content-Type": "application/json; charset=utf-8" },
      body: method === "POST" ? JSON.stringify(body ?? {}) : undefined,
      signal: AbortSignal.timeout(2 * patience),
    });
    const { value } = await response.json();
    if (!response.ok) {
      throw new Error(`${method} ${path.replace(/^\/session\/[^/]+/, "")}: ${value?.error}: ${value?.message}`);
    }
    return value;
  }

  /** A window of its own, without anything from the one before. */
  async open({ width, height = 900, dark = false, finger = width < 768 }) {
    const before = this.#busy;
    let gone;
    this.#busy = new Promise((resolve) => (gone = resolve));
    await before;
    if (dark || finger) {
      gone();
      throw new Unable(dark ? "it looks like the rest of the Mac" : "a Mac has no finger");
    }
    try {
      const { sessionId } = await this.send("POST", "/session", { capabilities: { alwaysMatch: wanted } });
      const page = new Page(this, `/session/${sessionId}`, gone);
      try {
        await page.resize({ width, height });
      } catch (err) {
        await page.close();
        throw err;
      }
      return page;
    } catch (err) {
      gone();
      throw err;
    }
  }

  async close() {
    await this.#busy;
    this.#driver.kill();
  }
}

const cannot = (why) => () => {
  throw new Unable(why);
};

class Page {
  #safari;
  #path;
  #gone;

  constructor(safari, path, gone) {
    this.#safari = safari;
    this.#path = path;
    this.#gone = gone;
  }

  #send(method, path, body) {
    return this.#safari.send(method, this.#path + path, body);
  }

  /** Nobody can ask for these. */
  complaints = () => [];
  questions = cannot("what the browser asks goes away by itself");
  reloadAndStay = cannot("what the browser asks goes away by itself");
  closeWindow = cannot("what the browser asks goes away by itself");
  travel = cannot("the time zone is that of the Mac");
  compose = cannot("nothing can write with an input method");
  dragFiles = cannot("nothing can bring files");
  cancelDrag = cannot("nothing can press Escape for the system");
  keepsPages = cannot("while it is driven, it keeps no pages to go back to");
  swipe = cannot("a Mac has no finger");
  flick = cannot("a Mac has no finger");
  fingers = cannot("a Mac has no finger");

  /** The size is that of the page, without the bars of the window. */
  async resize({ width, height = 900, dark = false, finger = width < 768 }) {
    if (dark || finger) {
      throw new Unable("a Mac has no finger, and its colours stay");
    }
    let rect = { width, height };
    for (let i = 0; i < 3; i++) {
      await this.#send("POST", "/window/rect", { x: 0, y: 0, ...rect });
      const [w, h] = await this.run("[innerWidth, innerHeight]");
      if (w === width && h >= Math.min(height, 700)) {
        return;
      }
      rect = { width: rect.width + width - w, height: rect.height + height - h };
    }
    throw new Unable(`the screen has no room for ${width} x ${height}`);
  }

  /** Evaluates an expression, and waits for a promise. */
  async run(expression) {
    const script = `const done = arguments[arguments.length - 1];
      (async () => (0, eval)(arguments[0]))().then((v) => done({ v: v === undefined || typeof v === "function" ? null : JSON.stringify(v) ?? null }), (e) => done({ e: String(e) }));`;
    const { v, e } = await this.#send("POST", "/execute/async", { script, args: [expression] });
    if (e) {
      throw new Error(`${expression.slice(0, 300)}: ${e}`);
    }
    return v === null || v === undefined ? undefined : JSON.parse(v);
  }

  /** Waits until an expression is true. What it needs on the page goes into `first`, which is evaluated before it each time. */
  async until(expression, first = "true") {
    const end = Date.now() + patience;
    for (;;) {
      // A page that is being loaded cannot be asked.
      if (await this.run(`${first} && !!(${expression})`).catch(() => false)) {
        return;
      }
      if (Date.now() > end) {
        throw new Error(`still not true: ${expression}\n${await this.run(seen)}`);
      }
      await new Promise((resolve) => setTimeout(resolve, 30));
    }
  }

  goto(url) {
    return this.#send("POST", "/url", { url });
  }

  async reload() {
    await this.run("window.beforeReload = true");
    await this.#send("POST", "/refresh");
    await this.until("!window.beforeReload && document.readyState === 'complete'");
  }

  #keys(...actions) {
    return this.#send("POST", "/actions", { actions: [{ type: "key", id: "keyboard", actions }] });
  }

  /** Presses a key: "Escape", "Tab", "e". */
  async press(name, { shift = false, ctrl = false } = {}) {
    const [key, also] = await onMac(this, name, ctrl);
    const held = [...(also ? [{ Alt: "\uE00A", Meta: "\uE03D" }[also]] : []), ...(ctrl && also !== "Meta" ? [controlKey] : []), ...(shift ? [shiftKey] : []), special[key] ?? key];
    return this.#keys(...held.map((value) => ({ type: "keyDown", value })), ...held.toReversed().map((value) => ({ type: "keyUp", value })));
  }

  /** Letter by letter, because nothing else writes into the page. */
  async type(text) {
    if (text) {
      await this.#keys(...[...text].flatMap((value) => [{ type: "keyDown", value }, { type: "keyUp", value }]));
    }
  }

  clickAt(x, y) {
    return this.mouse(["down", x, y], ["up", x, y]);
  }

  /** What a mouse does, one thing after the other: ["down", x, y], ["move", x, y], ["up", x, y]. */
  mouse(...steps) {
    const types = { down: "pointerDown", up: "pointerUp" };
    const actions = steps.flatMap(([what, x, y]) => [
      { type: "pointerMove", duration: 20, x: Math.round(x), y: Math.round(y), origin: "viewport" },
      ...(types[what] ? [{ type: types[what], button: 0 }] : []),
    ]);
    return this.#send("POST", "/actions", { actions: [{ type: "pointer", id: "mouse", parameters: { pointerType: "mouse" }, actions }] });
  }

  /** A picture as PNG. */
  async picture() {
    return Buffer.from(await this.#send("GET", "/screenshot"), "base64");
  }

  async close() {
    await this.#send("DELETE", "").finally(this.#gone);
  }
}
