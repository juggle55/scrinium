// What visitors of the demo see first: that nothing here is real. It looks like the dialogs of the app, see Modal.tsx.

import { readFileSync } from "node:fs";

type Words = { title: string; text: string; start: string; install: string };

export function welcome(language: string) {
  const { demo } = JSON.parse(readFileSync(new URL(`../../locales/${language}.json`, import.meta.url), "utf8")) as { demo: Words };
  const add = <K extends keyof HTMLElementTagNameMap>(to: HTMLElement, name: K, className: string, text = "") => {
    const element = document.createElement(name);
    element.className = className;
    element.textContent = text;
    to.append(element);
    return element;
  };
  const dialog = add(document.body, "dialog", "m-auto w-full max-w-[min(28rem,calc(100%-2rem))] rounded-card bg-surface-raised p-0 text-text shadow-float backdrop:bg-shade/45");
  dialog.ariaLabel = demo.title;
  dialog.dataset.demo = "";
  const content = add(dialog, "div", "space-y-4 p-5");
  add(content, "h2", "font-semibold", demo.title);
  add(content, "p", "", demo.text);
  const buttons = add(content, "div", "flex flex-wrap items-center justify-end gap-4");
  add(buttons, "a", "py-3 underline", demo.install).href = "https://github.com/juggle55/scrinium#install";
  const start = add(buttons, "button", "inline-flex min-h-11 items-center rounded-control bg-accent px-4 text-14 font-semibold text-on-accent hover:bg-accent/90 max-md:min-h-12 max-md:text-15", demo.start);
  start.autofocus = true;
  start.onclick = () => dialog.close();
  dialog.onclose = () => dialog.remove();
  dialog.showModal();
}
