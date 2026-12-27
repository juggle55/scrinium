// Fields of a form in the panel at the side, by their names.

import { ask, until } from "./browser.mjs";

export const panel = "document.querySelector('[data-panel]')";
export const field = (name) => `[...${panel}.querySelectorAll("label")].find((l) => l.innerText.trim().startsWith("${name}"))?.querySelector("input, select, textarea")`;

/** Replaces what is in a field, as typing does. */
export const fill = async (page, name, text) => {
  await until(page, field(name));
  await ask(page, `(${field(name)}.focus(), ${field(name)}.select())`);
  await page.type(text);
};

/** Chooses something in a list. */
export const pick = (page, name, value) => ask(page, `(() => {
  const field = ${field(name)};
  Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, "value").set.call(field, "${value}");
  field.dispatchEvent(new Event("change", { bubbles: true }));
})()`);
