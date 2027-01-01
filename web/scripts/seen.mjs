// What a page shows when a test gives up, as an expression for it: where it is, what has the focus, the cursor, and what is
// open. The text of a page alone begins with the folders, which say little, and leaves out what is in a field.

export const seen = `(() => {
  const active = document.activeElement;
  const { anchorNode, anchorOffset } = getSelection();
  const box = [...document.querySelectorAll("dialog[open]")].at(-1) ?? document.querySelector("[data-compose]") ?? document.querySelector("main") ?? document.body;
  const fields = [...box.querySelectorAll("input:not([type=file]), textarea")].map((f) => (f.ariaLabel || f.name || f.type) + "=" + JSON.stringify(f.type === "checkbox" ? f.checked : f.type === "password" ? "" : f.value.slice(0, 60)));
  return [
    "at " + location.href + ", " + (performance.getEntriesByType("navigation")[0]?.type ?? "") + " " + Math.round(performance.now() / 1000) + " s ago",
    "focus: " + active?.tagName + " " + (active?.ariaLabel ?? active?.innerText?.slice(0, 40) ?? ""),
    "cursor: " + (anchorNode ? anchorNode.nodeName + " " + JSON.stringify(anchorNode.textContent.slice(0, 40)) + " " + anchorOffset : "none"),
    "notice: " + (document.querySelector("[role=status].fixed")?.innerText ?? ""),
    "editor: " + JSON.stringify(document.querySelector("[data-editor]")?.innerText.slice(0, 120) ?? ""),
    "open: " + box.innerText.replace(/\\n+/g, " | ").slice(0, 400),
    "fields: " + fields.join(", ").slice(0, 400),
    "page: " + document.body.innerText.replace(/\\n+/g, " | ").slice(0, 300),
  ].join("\\n");
})()`;

/** What is there of a page that stays empty: how far it was loaded, and what it may do there. */
export const loaded = `(() => {
  const files = performance.getEntriesByType("resource");
  const unfinished = [...document.querySelectorAll("script[src], link[href]")].map((e) => e.src || e.href).filter((url) => !files.some((f) => f.name === url));
  return [
    "state: " + document.readyState + ", fonts " + document.fonts?.status + ", secure " + isSecureContext + ", cookies " + navigator.cookieEnabled,
    "files: " + files.length + ", the last ones " + files.slice(-4).map((f) => f.name.replace(location.origin, "") + " " + (f.responseStatus ?? "") + " " + Math.round(f.duration) + " ms").join(", "),
    "not loaded: " + unfinished.join(", ").slice(0, 300),
    "page: " + document.documentElement.outerHTML.replace(/\\s+/g, " ").slice(-300),
    "said: " + (window.scriniumSaid ?? []).slice(0, 5).join(" | ").slice(0, 500),
    navigator.userAgent,
  ].join("\\n");
})()`;

/**
 * What a key is called on a Mac, for the same effect. The page itself takes Control as well as Command. In a text, Home and End lead nowhere, and Tab leaves out buttons and links
 * unless Option is held. That is the choice of Apple, and users can change it. Returns the key and the one to hold.
 */
export async function onMac(page, key, ctrl) {
  if (process.platform !== "darwin") {
    return [key];
  }
  if (key === "Tab") {
    return [key, "Alt"];
  }
  if (key === "a" && ctrl) {
    return [key, "Meta"]; // with Control, it goes to the beginning of the line
  }
  const inText = ["Home", "End"].includes(key) && (await page.run("document.activeElement.isContentEditable || document.activeElement.matches('input, textarea')"));
  return inText ? [key === "Home" ? "ArrowLeft" : "ArrowRight", "Meta"] : [key];
}
