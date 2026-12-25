// The theme and light or dark, before anything is painted. index.html loads this file
// before the styles. It is a file because the Content-Security-Policy allows no
// scripts inside of the page.
//
// It is the only place that knows what this device remembers. The app calls
// scriniumLook, see web/src/look.ts.
(() => {
  const root = document.documentElement;
  const key = "scrinium.look";
  const system = window.matchMedia("(prefers-color-scheme: dark)");
  let look = { theme: "", mode: "system" };

  function show() {
    // A theme that is gone gets the colours of the default, see scrinium.css.
    root.dataset.theme = look.theme || "scrinium";
    root.dataset.mode = look.mode === "system" ? (system.matches ? "dark" : "light") : look.mode;
    colorBar();
    window.dispatchEvent(new Event("scrinium:look"));
  }

  /** The bar of the browser, or of the installed app. */
  function colorBar() {
    const color = getComputedStyle(root).getPropertyValue("--surface-side").trim();
    if (color) {
      document.querySelectorAll('meta[name="theme-color"]').forEach((meta) => meta.setAttribute("content", color));
    }
  }

  function clean(value) {
    const { theme, mode } = Object(value);
    return {
      theme: typeof theme === "string" && /^[a-z0-9-]{1,40}$/.test(theme) ? theme : "",
      mode: ["light", "dark"].includes(mode) ? mode : "system",
    };
  }

  // Storage can be missing, full or forbidden, as in private windows. Then the choice
  // lasts as long as the page.
  function stored(action) {
    try {
      return action(window.localStorage);
    } catch {
      return null;
    }
  }

  try {
    look = clean(JSON.parse(stored((s) => s.getItem(key))));
  } catch {
    // Not ours.
  }

  /** Shows a look and keeps it for the next start. Without one, the device forgets it. */
  window.scriniumLook = (next) => {
    look = clean(next);
    stored((s) => (next ? s.setItem(key, JSON.stringify(look)) : s.removeItem(key)));
    show();
  };

  show();
  system.addEventListener("change", show);
  // The styles are not there yet.
  document.addEventListener("DOMContentLoaded", colorBar);
})();
