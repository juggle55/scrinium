import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import vm from "node:vm";
import type { Preferences, User } from "./apiTypes";
import { lookOf, type Look } from "./look.ts";

const code = readFileSync(new URL("../public/theme.js", import.meta.url), "utf8");
const key = "scrinium.look";

/** Runs theme.js on a device. storage undefined: the browser forbids it. */
function start({ stored, storage = true, dark = false }: { stored?: string; storage?: boolean; dark?: boolean } = {}) {
  const kept = new Map<string, string>(stored === undefined ? [] : [[key, stored]]);
  const system = { matches: dark, change: () => {}, addEventListener: (_: string, listener: () => void) => void (system.change = listener) };
  const metas = [{ content: "" }, { content: "" }].map((meta) => ({ ...meta, setAttribute(_: string, value: string) { this.content = value; } }));
  const root = { dataset: {} as Record<string, string> };
  let events = 0;
  let ready = () => {};
  const window = {
    matchMedia: () => system,
    dispatchEvent: () => events++,
    get localStorage() {
      if (!storage) {
        throw new Error("SecurityError");
      }
      return { getItem: (k: string) => kept.get(k) ?? null, setItem: (k: string, v: string) => void kept.set(k, v), removeItem: (k: string) => void kept.delete(k) };
    },
    scriniumLook: undefined as unknown as (look: Look | null) => void,
  };
  vm.runInNewContext(code, {
    window,
    Event: class {},
    getComputedStyle: () => ({ getPropertyValue: (name: string) => ` ${name} of ${root.dataset.theme} ${root.dataset.mode}` }),
    document: { documentElement: root, querySelectorAll: () => metas, addEventListener: (_: string, listener: () => void) => void (ready = listener) },
  });
  return {
    shown: () => `${root.dataset.theme} ${root.dataset.mode}`,
    choose: (look: Look | null) => window.scriniumLook(look),
    systemTurns: (matches: boolean) => {
      system.matches = matches;
      system.change();
    },
    ready: () => ready(),
    kept: () => kept.get(key),
    bar: () => metas.map((m) => m.content),
    events: () => events,
  };
}

test("the first start has the default theme and the mode of the system", () => {
  assert.equal(start().shown(), "scrinium light");
  assert.equal(start({ dark: true }).shown(), "scrinium dark");
  assert.equal(start().kept(), undefined);
});

test("the next start looks like the last one", () => {
  const first = start();
  first.choose({ theme: "neutral", mode: "dark" });
  assert.equal(first.shown(), "neutral dark");
  assert.equal(start({ stored: first.kept() }).shown(), "neutral dark");
  assert.equal(start({ stored: first.kept(), dark: false }).shown(), "neutral dark");
});

test("a change of the system's mode counts, unless another one is chosen", () => {
  const device = start();
  const before = device.events();
  device.systemTurns(true);
  assert.equal(device.shown(), "scrinium dark");
  assert.ok(device.events() > before, "the app is not told");
  device.choose({ theme: "", mode: "light" });
  device.systemTurns(false);
  device.systemTurns(true);
  assert.equal(device.shown(), "scrinium light");
  device.choose({ theme: "", mode: "system" });
  assert.equal(device.shown(), "scrinium dark");
});

test("it works without storage, and with nonsense in it", () => {
  const device = start({ storage: false, dark: true });
  assert.equal(device.shown(), "scrinium dark");
  device.choose({ theme: "contrast", mode: "light" });
  assert.equal(device.shown(), "contrast light");
  device.choose(null);
  assert.equal(device.shown(), "scrinium dark");
  for (const stored of ["", "{", "null", "3", '"x"', "[]", '{"theme":7,"mode":"blue"}', '{"theme":"a b\\"","mode":null}']) {
    assert.equal(start({ stored }).shown(), "scrinium light", stored);
  }
});

test("a theme that is gone has the colours of the default", () => {
  assert.equal(start({ stored: '{"theme":"gone","mode":"dark"}' }).shown(), "gone dark");
  // Without any weight, so that every theme that exists wins.
  const css = readFileSync(new URL("themes/scrinium.css", import.meta.url), "utf8");
  assert.match(css, /^:where\(:root\),\n\[data-theme="scrinium"\] \{/m);
  assert.match(css, /^:where\(:root\[data-mode="dark"\]\),\n\[data-theme="scrinium"\]\[data-mode="dark"\] \{/m);
});

test("the bar of the browser has the colour of headers", () => {
  const device = start();
  device.ready();
  assert.deepEqual(device.bar(), Array(2).fill("--surface-side of scrinium light"));
  device.choose({ theme: "neutral", mode: "dark" });
  assert.deepEqual(device.bar(), Array(2).fill("--surface-side of neutral dark"));
});

test("the server's choice wins, and logging out makes the device forget it", () => {
  const user = { id: 1 } as unknown as User;
  const preferences = { theme: "contrast", colorMode: "dark" } as Preferences;
  // Not known yet: what the device remembers stays.
  assert.equal(lookOf(undefined, undefined), undefined);
  assert.equal(lookOf(user, undefined), undefined);

  const device = start({ stored: '{"theme":"neutral","mode":"light"}' });
  device.choose(lookOf(user, preferences)!);
  assert.equal(device.shown(), "contrast dark");
  assert.equal(device.kept(), '{"theme":"contrast","mode":"dark"}');
  device.choose(lookOf(null, preferences)!);
  assert.equal(device.shown(), "scrinium light");
  assert.equal(device.kept(), undefined);
});
