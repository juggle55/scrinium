// Drives Firefox and WebKit, the engine of Safari, for the same tests as Chrome: this has the same functions as chrome.mjs.
// It needs Playwright, which is not one of the packages: `make browsers` gets it, with the version that is written there.

import { existsSync } from "node:fs";
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";
import { addFingers } from "./fingers.mjs";
import { onMac, seen } from "./seen.mjs";

/** How long something may take before a test gives up. */
const patience = Number(process.env.PATIENCE ?? 30_000);

/** What a browser cannot do. The test is skipped, and says why. */
export class Unable extends Error {}

/** A browser has not answered. */
export class Silent extends Error {}

/** firefox or webkit. Without it, the tests run in Chrome. */
export const engine = process.env.SCRINIUM_TEST_ENGINE;

/** Without an answer, a test would never end and not say why. */
function answered(promise, what) {
  let timer;
  const late = new Promise((_, reject) => (timer = setTimeout(() => reject(new Silent(`the browser has not answered: ${what}`)), 2 * patience)));
  return Promise.race([promise, late]).finally(() => clearTimeout(timer));
}

/** Firefox gets slower with every window that it has ever had, so it begins anew after so many. */
const enough = 40;

export class OtherBrowser {
  #kind;
  /** The one that opens windows now, and how many it has had and has. */
  #now;
  /** All that were started. The process does not end before they do. */
  #all = [];

  static async start() {
    const folder = fileURLToPath(new URL("../node_modules/.browsers/node_modules/playwright-core", import.meta.url));
    if (!existsSync(folder)) {
      throw new Error("Playwright is missing: run make browsers");
    }
    const playwright = createRequire(import.meta.url)(folder);
    if (!["firefox", "webkit"].includes(engine)) {
      throw new Error(`SCRINIUM_TEST_ENGINE can be firefox or webkit, and not ${engine}`);
    }
    const other = new OtherBrowser();
    other.#kind = playwright[engine];
    other.#now = other.#launch();
    await other.#now.browser;
    return other;
  }

  #launch() {
    const one = { browser: this.#kind.launch(), had: 0, has: 0 };
    this.#all.push(one);
    return one;
  }

  /** One that is no longer the current one goes with its last window. */
  async #left(one) {
    one.has--;
    if (one !== this.#now && one.has === 0) {
      await this.#end(one);
    }
  }

  async #end(one) {
    await answered(one.browser.then((b) => b.close()), "the end of a browser");
  }

  /** A window with a history and a storage of its own. */
  open(options) {
    return answered(this.#open(options), "a new window");
  }

  async #open({ before, language = "de-DE", width, height = 900, dark = false, scale = 1, finger = width < 768 }) {
    if (engine === "firefox" && this.#now.had >= enough) {
      const old = this.#now;
      this.#now = this.#launch();
      if (old.has === 0) {
        await this.#end(old); // no window is left that would do it, and the tests would never end
      }
    }
    const one = this.#now;
    one.had++;
    one.has++;
    const context = await (await one.browser).newContext({
      locale: language,
      timezoneId: "Europe/Berlin",
      viewport: { width, height },
      deviceScaleFactor: scale,
      hasTouch: finger,
      ...(engine === "webkit" && { isMobile: width < 768 }),
      colorScheme: dark ? "dark" : "light",
      reducedMotion: "reduce",
    });
    context.setDefaultTimeout(patience);
    await context.addInitScript(addFingers);
    // Safari has it, but not WebKit on Linux. The tests bring their own passkeys, and on a Mac, theirs did not stay in the real one.
    if (engine === "webkit") {
      await context.addInitScript(() => Object.defineProperty(navigator, "credentials", { value: {}, configurable: true }));
    }
    if (before) {
      await context.addInitScript({ content: before });
    }
    const page = await context.newPage();
    if (engine === "firefox") {
      await page.goto("data:text/html,"); // the empty page at the beginning counts in the history of the others
    }
    return new Page(context, page, finger, one, () => this.#left(one));
  }

  /** Opens the next windows in another one, because this page has no answer any more. The old one goes at the end. */
  leave(page) {
    if (page.abandon() === this.#now) {
      this.#now = this.#launch();
    }
  }

  async close() {
    // Also those with a window that did not close.
    await Promise.all(this.#all.map((one) => this.#end(one).catch(() => {})));
  }
}

class Page {
  #context;
  #page;
  #finger;
  #browser;
  #left;
  #complaints = [];
  /** What the browser has said while the page was loaded, also what is no mistake. */
  #said = [];
  #questions = [];
  /** The window was to close, and has. */
  #closing = false;
  #gone = false;
  #asking = false;
  #refusing = false;
  #downs = { at: "", count: 0 };
  #pressed = false;
  #pulled = false;
  #resting;
  #lastRest;

  constructor(context, page, finger, browser, left) {
    this.#browser = browser;
    this.#context = context;
    this.#page = page;
    this.#finger = finger;
    this.#left = left;
    // What a browser says by itself is no mistake of the page: about a file that is missing or damaged, and that what was
    // left to measure is measured with the next picture.
    const complain = (what) => /Loading module from|XML Parsing Error|ResizeObserver loop/.test(what) || this.#complaints.push(JSON.stringify(what));
    const say = (what) => this.#said.length < 12 && this.#said.push(what.slice(0, 250));
    page.on("pageerror", (err) => say(`error: ${err.message}`));
    page.on("console", (line) => say(`${line.type()}: ${line.text()}`));
    page.on("requestfailed", (request) => say(`failed: ${request.url()} ${request.failure()?.errorText}`));
    page.on("response", (answer) => answer.status() >= 400 && say(`${answer.status()}: ${answer.url()}`));
    page.on("pageerror", (err) => complain(`${err.message}\n${err.stack}`));
    page.on("console", (said) => {
      if ((said.type() === "error" && said.args().length > 0) || said.text().startsWith("a page is missing")) {
        complain(said.text());
      }
    });
    // Whoever leaves a page while it loads another one ends that, and here the page still hears of it.
    page.on("domcontentloaded", () => (this.#complaints = this.#complaints.filter((c) => !c.includes("a page is missing"))));
    page.on("close", () => (this.#gone = true));
    page.on("dialog", async (dialog) => {
      this.#asking = true;
      const closed = new Promise((resolve) => page.once("close", resolve)); // a window that goes may not answer any more
      await Promise.race([(this.#refusing ? dialog.dismiss() : dialog.accept()).catch(() => {}), closed]);
      this.#questions.push(dialog.type()); // only now, because until then the page cannot ask the server for anything
    });
  }

  complaints() {
    return this.#complaints;
  }

  said() {
    return this.#said;
  }

  questions() {
    this.#asked();
    return this.#questions;
  }

  /** On a busy computer, WebKit closes a window before its page has answered whether to ask. */
  #asked() {
    if (engine === "webkit" && this.#closing && this.#gone && !this.#asking) {
      throw new Unable("it has closed the window without waiting for the question");
    }
  }

  travel() {
    throw new Unable("the time zone stays that of the start");
  }

  async resize({ width, height = 900, dark = false, finger = width < 768 }) {
    if (finger !== this.#finger) {
      throw new Unable("a finger is there from the start, or never");
    }
    await answered(this.#page.setViewportSize({ width, height }), "another size");
    await answered(this.#page.emulateMedia({ colorScheme: dark ? "dark" : "light", reducedMotion: "reduce" }), "other colours");
  }

  /** Evaluates an expression, and waits for a promise. */
  run(expression) {
    const answer = this.#page.evaluate(async (code) => {
      const value = await (0, eval)(code);
      return value === undefined || typeof value === "function" ? undefined : JSON.parse(JSON.stringify(value) ?? "null");
    }, expression);
    return answered(answer, expression.slice(0, 300));
  }

  /** Waits until an expression is true. What it needs on the page goes into `first`, which is evaluated before it each time. */
  async until(expression, first = "true") {
    const end = Date.now() + patience;
    for (;;) {
      this.#asked();
      // A page that is being loaded has no context to ask.
      if (await this.run(`${first} && !!(${expression})`).catch(() => false)) {
        return;
      }
      if (Date.now() > end) {
        throw new Error(`still not true: ${expression}\n${await this.run(seen)}`);
      }
      await new Promise((resolve) => setTimeout(resolve, 20));
    }
  }

  keepsPages() {
    throw new Unable("while it is driven, it keeps no pages to go back to");
  }

  async goto(url) {
    await this.#page.goto(url, { waitUntil: "commit" });
  }

  async reload() {
    await this.run("window.beforeReload = true");
    const loaded = "!window.beforeReload && document.readyState === 'complete'";
    const before = this.#questions.length;
    // On a Mac, WebKit sometimes forgets about it while a part of the page is being loaded.
    for (const end = Date.now() + patience; Date.now() < end; ) {
      await this.#page.reload({ waitUntil: "commit" }).catch(() => {}); // if the browser asks first, the answer is lost on the way
      for (const enough = Date.now() + 5000; Date.now() < enough; await new Promise((resolve) => setTimeout(resolve, 20))) {
        if (await this.run(loaded).catch(() => false)) {
          return;
        }
      }
      if (this.#questions.length > before || !(await this.run("window.beforeReload").catch(() => false))) {
        break; // it is on its way, and only slow
      }
    }
    await this.until(loaded);
  }

  /** Tries to load the page again, and says no when the browser asks. */
  async reloadAndStay() {
    const before = this.#questions.length;
    this.#refusing = true;
    this.#page.reload({ waitUntil: "commit" }).catch(() => {});
    const end = Date.now() + patience;
    while (this.#questions.length === before) {
      if (Date.now() > end) {
        throw new Error("the browser has not asked");
      }
      await new Promise((resolve) => setTimeout(resolve, 20));
    }
    this.#refusing = false;
  }

  /** Closes the window as its user does, and says yes or no if the browser asks. */
  async closeWindow({ stay = false } = {}) {
    this.#refusing ||= stay;
    this.#closing = true;
    this.#page.close({ runBeforeUnload: true }).catch(() => {});
  }

  /** Drags files over an element, and drops them there: "over" and "drop" are for each part. The page only gets the events. */
  async dragFiles(files, x, y, what) {
    const { readFileSync } = await import("node:fs");
    const { basename } = await import("node:path");
    const content = files.map((path) => ({ name: basename(path), type: path.endsWith(".png") ? "image/png" : "", base64: readFileSync(path).toString("base64") }));
    const dragged = this.#page.evaluate(
      ({ content, x, y, types }) => {
        const dataTransfer = new DataTransfer();
        for (const { name, type, base64 } of content) {
          dataTransfer.items.add(new File([Uint8Array.from(atob(base64), (c) => c.charCodeAt(0))], name, { type }));
        }
        for (const type of types) {
          document.elementFromPoint(x, y).dispatchEvent(new DragEvent(type, { bubbles: true, cancelable: true, composed: true, clientX: x, clientY: y, dataTransfer }));
        }
      },
      { content, x, y, types: what === "over" ? ["dragenter", "dragover"] : ["drop"] },
    );
    await answered(dragged, `files at ${x}, ${y}`);
  }

  /** Presses a key: "Escape", "Tab", "e". */
  async press(name, { shift = false, ctrl = false } = {}) {
    const [key, held] = engine === "webkit" ? await onMac(this, name, ctrl) : [name];
    await answered(this.#page.keyboard.press(`${held ? `${held}+` : ""}${ctrl && held !== "Meta" ? "Control+" : ""}${shift ? "Shift+" : ""}${key === " " ? "Space" : key}`), `the key ${key}`);
  }

  async type(text) {
    if (text) { // Firefox does not know what to do with nothing
      await answered(this.#page.keyboard.insertText(text), `writing ${text.slice(0, 100)}`);
    }
  }

  /** Writes with an input method. That is what insertText does in Firefox. */
  compose(...steps) {
    if (engine === "webkit") {
      throw new Unable("nothing can write with an input method");
    }
    return this.type(steps.at(-1));
  }

  /** Clicks a place on the page, with whatever is there. */
  async clickAt(x, y) {
    await answered(this.#page.mouse.click(x, y), `a click at ${x}, ${y}`);
  }

  /** What a mouse does, one thing after the other: ["down", x, y], ["move", x, y], ["up", x, y]. */
  mouse(...steps) {
    return answered(this.#mouse(steps), `the mouse at ${JSON.stringify(steps)}`);
  }

  async #mouse(steps) {
    const { mouse } = this.#page;
    clearInterval(this.#resting);
    await this.#lastRest;
    for (const [what, x, y] of steps) {
      await mouse.move(x, y);
      if (what === "down") {
        // Twice at the same place is a double click.
        const at = `${x} ${y}`;
        this.#downs = { at, count: this.#downs.at === at ? this.#downs.count + 1 : 1 };
        await mouse.down({ clickCount: this.#downs.count });
      } else if (what === "up") {
        await mouse.up({ clickCount: this.#downs.count });
        if (this.#pulled && engine === "webkit") {
          await mouse.up(); // it takes the first one for the end of dragging, and the button for still being pressed
        }
      } else {
        this.#downs.at = "";
      }
      this.#pulled = what === "move" && (this.#pulled || this.#pressed);
      this.#pressed = what === "down" || (what === "move" && this.#pressed);
    }
    // Browsers go on saying where something is dragged while the mouse rests. Here, only a movement does that.
    const [, x, y] = steps.at(-1);
    if (this.#pulled) {
      let by = 0;
      let done = true;
      this.#resting = setInterval(() => {
        if (done) { // a slow computer would have more and more of them to do
          done = false;
          this.#lastRest = mouse.move(x + (by = 0.5 - by), y).catch(() => {}).finally(() => (done = true));
        }
      }, 100);
    }
  }

  cancelDrag() {
    throw new Unable("nothing can press Escape for the system while something is dragged");
  }

  /** Moves a finger from one place to another, as [x, y]. */
  async swipe(from, to) {
    const at = (share) => [from[0] + (to[0] - from[0]) * share, from[1] + (to[1] - from[1]) * share];
    await this.fingers([from], [at(0.25)], [at(0.5)], [at(0.75)], [to], []);
  }

  /** The same within so many milliseconds, as the page sees it. */
  async flick(from, to, duration) {
    const at = (share) => [from[0] + (to[0] - from[0]) * share, from[1] + (to[1] - from[1]) * share];
    const shares = [0, 0.25, 0.5, 0.75, 1];
    await this.#fingers([...shares.map((share) => [at(share)]), []], [...shares, 1].map((share) => share * duration));
  }

  /** What fingers do, one thing after the other: where all of them are on the page, as [x, y]. None is left after []. */
  fingers(...steps) {
    return this.#fingers(steps);
  }

  async #fingers(steps, times) {
    // One after the other, with a picture in between, as a screen would report them. All at once goes to the page: on a busy
    // computer, a finger that waits for the next question would be one that holds something.
    const moved = this.#page.evaluate(
      async ([steps, times]) => {
        const begin = performance.now();
        for (const [i, places] of steps.entries()) {
          if (i !== 1) { // the first movement comes at once, or a busy page would take the finger for one that holds
            await new Promise((done) => requestAnimationFrame(done));
          }
          window.scriniumFingers(places, times && begin + times[i]);
        }
      },
      [steps, times],
    );
    await answered(moved, `fingers at ${JSON.stringify(steps)}`);
  }

  /** A picture as PNG. */
  picture() {
    return this.#page.screenshot();
  }

  /** Stops without closing it, which would not be answered either. Says which browser it is in. */
  abandon() {
    clearInterval(this.#resting);
    return this.#browser;
  }

  async close() {
    clearInterval(this.#resting);
    await answered(this.#context.close(), "close");
    await this.#left();
  }
}
