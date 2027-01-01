// What a page shows when a test gives up, as an expression for it: where it is, what has the focus, the cursor, and what is
// open. The text of a page alone begins with the folders, which say little, and leaves out what is in a field.

export const seen = `(() => {
  const active = document.activeElement;
  const { anchorNode, anchorOffset } = getSelection();
  const box = [...document.querySelectorAll("dialog[open]")].at(-1) ?? document.querySelector("[data-compose]") ?? document.querySelector("main") ?? document.body;
  const fields = [...box.querySelectorAll("input:not([type=file]), textarea")].map((f) => (f.ariaLabel || f.name || f.type) + "=" + JSON.stringify(f.type === "checkbox" ? f.checked : f.type === "password" ? "" : f.value.slice(0, 60)));
  return [
    "at " + location.href,
    "focus: " + active?.tagName + " " + (active?.ariaLabel ?? active?.innerText?.slice(0, 40) ?? ""),
    "cursor: " + (anchorNode ? anchorNode.nodeName + " " + JSON.stringify(anchorNode.textContent.slice(0, 40)) + " " + anchorOffset : "none"),
    "notice: " + (document.querySelector("[role=status].fixed")?.innerText ?? ""),
    "editor: " + JSON.stringify(document.querySelector("[data-editor]")?.innerText.slice(0, 120) ?? ""),
    "open: " + box.innerText.replace(/\\n+/g, " | ").slice(0, 400),
    "fields: " + fields.join(", ").slice(0, 400),
    "page: " + document.body.innerText.replace(/\\n+/g, " | ").slice(0, 300),
  ].join("\\n");
})()`;
