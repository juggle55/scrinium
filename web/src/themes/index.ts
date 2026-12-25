import { createContext, useContext, useSyncExternalStore } from "react";
import { shades, type Shades } from "./data.ts";
import type { Token } from "./tokens.ts";

// Every file here is a theme, with its name as the id. A new one needs no other change.
const files = import.meta.glob("./*.css", { eager: true });

export const defaultTheme = "scrinium";
/** The default first. */
export const themes = Object.keys(files)
  .map((name) => name.slice("./".length, -".css".length))
  .sort((a, b) => Number(b === defaultTheme) - Number(a === defaultTheme) || a.localeCompare(b));

/** One that is gone counts as the default, and so does none. */
export const knownTheme = (id: string) => (themes.includes(id) ? id : defaultTheme);

export type Shown = { theme: string; mode: "light" | "dark" };

const cache = new Map<string, Record<string, string>>();

/** The colours of any theme, not only of the one on the page. The browser reads them from its file. */
export function colorsOf({ theme, mode }: Shown): (token: Token) => string {
  const key = `${theme} ${mode}`;
  let colors = cache.get(key);
  if (!colors) {
    colors = {};
    cache.set(key, colors);
  }
  const known = colors;
  return (token) => {
    if (!known[token]) {
      const probe = document.createElement("div");
      probe.dataset.theme = theme;
      probe.dataset.mode = mode;
      probe.hidden = true;
      document.body.append(probe);
      known[token] = getComputedStyle(probe).getPropertyValue(`--${token}`).trim();
      probe.remove();
    }
    return known[token];
  };
}

function subscribe(callback: () => void) {
  window.addEventListener("scrinium:look", callback); // from theme.js
  return () => window.removeEventListener("scrinium:look", callback);
}

/** For parts of a page that have a theme of their own. */
export const ShownTheme = createContext<Shown | null>(null);

/** What is shown here. */
export function useShown(): Shown {
  const { dataset } = document.documentElement;
  const page = useSyncExternalStore(subscribe, () => `${knownTheme(dataset.theme ?? "")} ${dataset.mode === "dark" ? "dark" : "light"}`);
  const [theme, mode] = page.split(" ");
  return useContext(ShownTheme) ?? { theme, mode: mode as Shown["mode"] };
}

const calculated = new Map<string, Shades>();

/** The colour of an account as it can be seen here, see data.ts. */
export function useShades(): (color: string) => Shades {
  const shown = useShown();
  return (account) => {
    const key = `${shown.theme} ${shown.mode} ${account}`;
    let known = calculated.get(key);
    if (!known) {
      const color = colorsOf(shown);
      known = shades(account, {
        pages: (["surface-side", "surface-list", "surface-read", "surface-raised"] as const).map(color),
        chosen: (["surface-rail", "selected"] as const).map(color),
        read: color("surface-read"),
        clear: shown.theme === "contrast",
      });
      calculated.set(key, known);
    }
    return known;
  };
}
