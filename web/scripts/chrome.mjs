// Drives a Chromium or Chrome that is installed, over its DevTools protocol, for tests
// that need a real browser. Nothing here waits for a time, only for something to happen.

import { spawn, spawnSync } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const names = [process.env.CHROME, "chromium", "google-chrome", "chromium-browser", "google-chrome-stable"];

/** The browser to use, if there is one. */
export const findChrome = () => names.find((name) => name && spawnSync(name, ["--version"], { stdio: "ignore" }).status === 0);

/** How long something may take before a test gives up. Computers in CI can be slow. */
const patience = Number(process.env.PATIENCE ?? 30_000);

/** A number in SCRINIUM_TEST_SLOW makes pages and answers slow, as in CI or worse, so that tests fail which look before
 * something has happened. With another number, the answers come in another order. */
export const slow = process.env.SCRINIUM_TEST_SLOW;

export class Chrome {
  #process;
  #socket;
  #dir;
  #last = 0;
  #waiting = new Map();
  /** What the pages have complained about, by their session. */
  complaints = new Map();
  /** What the browser has asked in its own words, such as "beforeunload", by their session, and which of them get a no. */
  questions = new Map();
  refusing = new Set();

  constructor(process, socket, dir) {
    this.#process = process;
    this.#socket = socket;
    this.#dir = dir;
    socket.addEventListener("message", ({ data }) => {
      const { id, result, error, method, params, sessionId } = JSON.parse(data);
      if (id !== undefined) {
        const waiting = this.#waiting.get(id);
        this.#waiting.delete(id);
        if (error) {
          waiting?.reject(new Error(`${waiting.method}: ${error.message}`));
        } else {
          waiting?.resolve(result ?? {});
        }
      } else if (method === "Page.javascriptDialogOpening") {
        this.questions.set(sessionId, [...(this.questions.get(sessionId) ?? []), params.type]);
        this.send("Page.handleJavaScriptDialog", { accept: !this.refusing.has(sessionId) }, sessionId).catch(() => {});
      } else if (method === "Runtime.exceptionThrown") {
        this.#complain(sessionId, JSON.stringify(params.exceptionDetails.exception?.description ?? params));
      } else if (method === "Runtime.consoleAPICalled" && (params?.type === "error" || String(params?.args[0]?.value).startsWith("a page is missing"))) {
        this.#complain(sessionId, JSON.stringify(params.args.map((a) => a.value ?? a.description)));
      }
    });
  }

  #complain(session, what) {
    this.complaints.set(session, [...(this.complaints.get(session) ?? []), what]);
  }

  static async start(path) {
    const dir = mkdtempSync(join(tmpdir(), "scrinium-chrome-"));
    const child = spawn(path, ["--headless=new", "--remote-debugging-port=0", `--user-data-dir=${dir}`, "--no-first-run", "--no-sandbox", "--disable-gpu", "--hide-scrollbars", "--blink-settings=primaryHoverType=2,availableHoverTypes=2,primaryPointerType=4,availablePointerTypes=4", "--force-color-profile=srgb", "about:blank"], {
      stdio: ["ignore", "ignore", "pipe"],
    });
    // Tests that are interrupted leave no browser behind.
    const end = () => child.kill("SIGKILL");
    process.once("exit", end);
    for (const signal of ["SIGINT", "SIGTERM"]) {
      process.once(signal, () => process.exit(1));
    }
    const address = await new Promise((resolve, reject) => {
      let said = "";
      child.stderr.on("data", (part) => {
        said += part.toString();
        const found = /DevTools listening on (ws:\S+)/.exec(said);
        if (found) {
          resolve(found[1]);
        }
      });
      child.on("exit", () => reject(new Error(`the browser has stopped: ${said}`)));
      child.on("error", reject);
    });
    const socket = new WebSocket(address);
    await new Promise((resolve, reject) => {
      socket.addEventListener("open", resolve);
      socket.addEventListener("error", reject);
    });
    return new Chrome(child, socket, dir);
  }

  send(method, params = {}, sessionId = undefined) {
    const id = ++this.#last;
    return new Promise((resolve, reject) => {
      // Without an answer, a test would never end and not say why.
      const timer = setTimeout(() => {
        this.#waiting.delete(id);
        reject(new Error(`the browser has not answered: ${method} ${JSON.stringify(params).slice(0, 300)}`));
      }, 2 * patience);
      const over = (then) => (value) => {
        clearTimeout(timer);
        then(value);
      };
      this.#waiting.set(id, { method: `${method} ${JSON.stringify(params).slice(0, 200)}`, resolve: over(resolve), reject: over(reject) });
      this.#socket.send(JSON.stringify({ id, method, params, sessionId }));
    });
  }

  /** A window with a history and a storage of its own. */
  async open(options) {
    const { browserContextId } = await this.send("Target.createBrowserContext");
    const { targetId } = await this.send("Target.createTarget", { url: "about:blank", browserContextId });
    const { sessionId } = await this.send("Target.attachToTarget", { targetId, flatten: true });
    const page = new Page(this, String(sessionId), String(browserContextId));
    await page.prepare(options);
    return page;
  }

  async close() {
    // It may have crashed. Waiting for it to stop would never end then.
    const gone = this.#process.exitCode ?? this.#process.signalCode ?? new Promise((resolve) => this.#process.once("exit", resolve));
    await this.send("Browser.close").catch(() => {});
    await gone;
    this.#socket.close();
    rmSync(this.#dir, { recursive: true, force: true, maxRetries: 5 });
  }
}

export class Page {
  #chrome;
  #session;
  #context;
  #pressed = false;
  #fingers = 0;
  #downs = { at: "", count: 0 };

  constructor(chrome, session, context) {
    this.#chrome = chrome;
    this.#session = session;
    this.#context = context;
  }

  complaints() {
    return this.#chrome.complaints.get(this.#session) ?? [];
  }

  #send(method, params = {}) {
    return this.#chrome.send(method, params, this.#session);
  }

  async prepare({ before, language = "de-DE", ...size }) {
    await this.#send("Page.enable");
    await this.#send("Runtime.enable");
    await this.travel("Europe/Berlin");
    await this.#send("Emulation.setFocusEmulationEnabled", { enabled: true });
    if (slow) {
      await this.#send("Emulation.setCPUThrottlingRate", { rate: 6 });
    }
    if (before) {
      await this.#send("Page.addScriptToEvaluateOnNewDocument", { source: before });
    }
    // What navigator.language says, and with it the first day of the week.
    const { userAgent } = await this.#send("Browser.getVersion");
    await this.#send("Emulation.setUserAgentOverride", { userAgent, acceptLanguage: language });
    await this.resize(size);
  }

  /** Changes the time zone, also of a page that is open. */
  travel(timezoneId) {
    return this.#send("Emulation.setTimezoneOverride", { timezoneId });
  }

  /** Below 768 px, it is a phone: without a mouse, with a finger. Larger ones can have a finger, too. scale is how many pixels of the screen there are for one of the page. */
  async resize({ width, height = 900, dark = false, scale = 1, finger = width < 768 }) {
    const phone = width < 768;
    await this.#send("Emulation.setDeviceMetricsOverride", { width, height, deviceScaleFactor: scale, mobile: phone });
    await this.#send("Emulation.setTouchEmulationEnabled", { enabled: finger });
    await this.#send("Emulation.setEmulatedMedia", {
      features: [
        { name: "prefers-color-scheme", value: dark ? "dark" : "light" },
        { name: "prefers-reduced-motion", value: "reduce" },
      ],
    });
  }

  /** Evaluates an expression, and waits for a promise. */
  async run(expression) {
    const { result, exceptionDetails } = await this.#send("Runtime.evaluate", { expression, awaitPromise: true, returnByValue: true, userGesture: true });
    if (exceptionDetails) {
      throw new Error(`${expression}: ${exceptionDetails.exception?.description}`);
    }
    return result.value;
  }

  /** Waits until an expression is true. What it needs on the page goes into `first`, which is evaluated before it each time. */
  async until(expression, first = "true") {
    const end = Date.now() + patience;
    for (;;) {
      // A page that is being loaded has no context to ask.
      if (await this.run(`${first} && !!(${expression})`).catch(() => false)) {
        return;
      }
      if (Date.now() > end) {
        throw new Error(`still not true: ${expression}\nat ${await this.run("location.href")}: ${await this.run("document.body.innerText.slice(0, 500)")}`);
      }
      await new Promise((resolve) => setTimeout(resolve, 20));
    }
  }

  /** For tests of a page that comes back as it was left. Other browsers do not keep any while they are driven. */
  keepsPages() {}

  async goto(url) {
    await this.#send("Page.navigate", { url });
  }

  async reload() {
    await this.run("window.beforeReload = true");
    await this.#send("Page.reload").catch(() => {}); // if the browser asks first, the answer is lost on the way
    await this.until("!window.beforeReload && document.readyState === 'complete'");
  }

  /** What the browser has asked in its own words. */
  questions() {
    return this.#chrome.questions.get(this.#session) ?? [];
  }

  /** Tries to load the page again, and says no when the browser asks. */
  async reloadAndStay() {
    const before = this.questions().length;
    this.#chrome.refusing.add(this.#session);
    this.#send("Page.reload").catch(() => {});
    const end = Date.now() + patience;
    while (this.questions().length === before) {
      if (Date.now() > end) {
        throw new Error("the browser has not asked");
      }
      await new Promise((resolve) => setTimeout(resolve, 20));
    }
    this.#chrome.refusing.delete(this.#session);
  }

  /** Closes the window as its user does, and says yes or no if the browser asks. */
  async closeWindow({ stay = false } = {}) {
    if (stay) {
      this.#chrome.refusing.add(this.#session);
    }
    // There is no answer if the window goes at once.
    this.#send("Page.close").catch(() => {});
  }

  /** Drags files over an element, and drops them there: "over" and "drop" are for each part. */
  async dragFiles(files, x, y, what) {
    const data = { items: [], files, dragOperationsMask: 1 };
    for (const type of what === "over" ? ["dragEnter", "dragOver"] : ["drop"]) {
      await this.#send("Input.dispatchDragEvent", { type, x, y, data });
    }
  }

  /** Presses a key with the codes that a keyboard sends: "Escape", "Tab", "e". */
  async press(key, { shift = false, ctrl = false } = {}) {
    const codes = { Escape: 27, Tab: 9, Enter: 13, ArrowUp: 38, ArrowDown: 40, ArrowLeft: 37, ArrowRight: 39, Home: 36, End: 35, PageUp: 33, PageDown: 34, Backspace: 8, Delete: 46 };
    const text = ctrl ? undefined : key.length === 1 ? key : key === "Enter" ? "\r" : undefined;
    const event = { key, windowsVirtualKeyCode: codes[key] ?? key.toUpperCase().charCodeAt(0), modifiers: (shift ? 8 : 0) + (ctrl ? 2 : 0) };
    await this.#send("Input.dispatchKeyEvent", { ...event, type: text ? "keyDown" : "rawKeyDown", text });
    await this.#send("Input.dispatchKeyEvent", { ...event, type: "keyUp" });
  }

  async type(text) {
    await this.#send("Input.insertText", { text });
  }

  /** Writes with an input method, as for Japanese, and as the keyboards of most phones do: the text grows, and is then taken. */
  async compose(...steps) {
    for (const text of steps) {
      await this.#send("Input.imeSetComposition", { text, selectionStart: text.length, selectionEnd: text.length });
    }
    await this.#send("Input.insertText", { text: steps.at(-1) });
  }

  /** Clicks a place on the page, with whatever is there. */
  async clickAt(x, y) {
    await this.#send("Input.dispatchMouseEvent", { type: "mouseMoved", x, y });
    await this.#send("Input.dispatchMouseEvent", { type: "mousePressed", x, y, button: "left", clickCount: 1 });
    await this.#send("Input.dispatchMouseEvent", { type: "mouseReleased", x, y, button: "left", clickCount: 1 });
  }

  /** What a mouse does, one thing after the other: ["down", x, y], ["move", x, y], ["up", x, y]. */
  async mouse(...steps) {
    const types = { down: "mousePressed", move: "mouseMoved", up: "mouseReleased" };
    for (const [what, x, y] of steps) {
      this.#pressed = what === "down" || (what === "move" && this.#pressed);
      if (what === "down") {
        // Twice at the same place is a double click.
        const at = `${x} ${y}`;
        this.#downs = { at, count: this.#downs.at === at ? this.#downs.count + 1 : 1 };
      } else if (what === "move") {
        this.#downs.at = "";
      }
      const button = what === "move" && !this.#pressed ? "none" : "left";
      await this.#send("Input.dispatchMouseEvent", { type: types[what], x, y, button, buttons: this.#pressed ? 1 : 0, clickCount: what === "move" ? 0 : this.#downs.count, pointerType: "mouse" });
    }
  }

  /** Ends a drag as Escape does. During one, the key goes to the system and never to the page, so there is a command for it. */
  async cancelDrag() {
    await this.#send("Input.cancelDragging");
    this.#pressed = false;
  }

  /** Moves a finger from one place to another, as [x, y]. */
  async swipe(from, to) {
    const at = (share) => [{ x: from[0] + (to[0] - from[0]) * share, y: from[1] + (to[1] - from[1]) * share }];
    await this.#send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: at(0) });
    for (const share of [0.25, 0.5, 0.75, 1]) {
      await this.#send("Input.dispatchTouchEvent", { type: "touchMove", touchPoints: at(share) });
    }
    await this.#send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
  }

  /** The same as swipe within so many milliseconds, as the page sees it. How fast this computer is makes no difference. */
  async flick(from, to, duration) {
    const begin = Date.now() / 1000;
    const steps = 4;
    for (let i = 0; i <= steps + 1; i++) {
      const share = Math.min(1, i / steps);
      const touchPoints = i > steps ? [] : [{ x: from[0] + (to[0] - from[0]) * share, y: from[1] + (to[1] - from[1]) * share }];
      await this.#send("Input.dispatchTouchEvent", { type: i === 0 ? "touchStart" : i > steps ? "touchEnd" : "touchMove", touchPoints, timestamp: begin + (share * duration) / 1000 });
    }
  }

  /** What fingers do, one thing after the other: where all of them are on the page, as [x, y]. None is left after []. */
  async fingers(...steps) {
    for (const places of steps) {
      const touchPoints = places.map(([x, y], id) => ({ x, y, id }));
      const type = touchPoints.length > this.#fingers ? "touchStart" : touchPoints.length < this.#fingers ? "touchEnd" : "touchMove";
      this.#fingers = touchPoints.length;
      await this.#send("Input.dispatchTouchEvent", { type, touchPoints });
    }
  }

  /** A picture as PNG. */
  async picture() {
    const { data } = await this.#send("Page.captureScreenshot", { format: "png" });
    return Buffer.from(data, "base64");
  }

  async close() {
    await this.#chrome.send("Target.disposeBrowserContext", { browserContextId: this.#context });
  }
}
