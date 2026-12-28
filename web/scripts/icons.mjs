// The icons of the README, for `make pictures`. A test asks for them, too, and compares them
// with the files.

import { readFileSync } from "node:fs";
import { icons } from "../src/ui/icons.ts";

// No part of Scrinium has this one, so it is only here: a drum, as for a database.
const backup = "M12 4c4.4 0 8 1.1 8 2.5S16.4 9 12 9 4 7.9 4 6.5 7.6 4 12 4zM4 6.5v11C4 18.9 7.6 20 12 20s8-1.1 8-2.5v-11M4 12c0 1.4 3.6 2.5 8 2.5s8-1.1 8-2.5";

/** What the README lists, with its drawing and the token of its colour. */
const parts = {
  mail: [icons.envelope, "mail"],
  calendar: [icons.calendar, "calendar"],
  contacts: [icons.contacts, "contacts"],
  tasks: [icons.tasks, "tasks"],
  search: [icons.search, "accent"],
  sharing: [icons.shared, "shared"],
  phone: [icons.device, "folder-drafts"],
  security: [icons.security, "success"],
  backup: [backup, "folder-archive"],
};

const css = readFileSync(new URL("../src/themes/scrinium.css", import.meta.url), "utf8");
const [light, dark] = css.split('[data-mode="dark"] {');
const colour = (of, token) => new RegExp(`--${token}: (#[0-9A-F]{6});`).exec(of)[1];

/** The files by their names. GitHub shows no colours of a page in a picture, so each is there twice. */
export const files = Object.fromEntries(
  Object.entries(parts).flatMap(([name, [path, token]]) =>
    [["light", light], ["dark", dark]].map(([mode, of]) => [
      `${name}-${mode}.svg`,
      `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="28" height="28" fill="none" stroke="${colour(of, token)}" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="${path}"/></svg>\n`,
    ]),
  ),
);
