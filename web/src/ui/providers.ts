// Drawings for the buttons of accounts, for the mail providers that Scrinium knows. They are our own and show something that
// goes with mail or with the name. The logos belong to the providers: whoever wants one can choose a file.

import { providerGrounds as grounds, providerInk as ink } from "../themes/data.ts";
import { icons } from "./icons.ts";

type Drawing = { ground: string; ink: string; path: string };

/** By the names in presets.ts. */
export const providerDrawings: Record<string, Drawing> = {
  Gmail: { ground: grounds.red, ink: ink.light, path: icons.sent },
  "Outlook.com / Microsoft 365": { ground: grounds.blue, ink: ink.light, path: "M4 5h16v14H4zM10 5v14M10 10h10" },
  Posteo: { ground: grounds.green, ink: ink.light, path: icons.leaf },
  "mailbox.org": { ground: grounds.olive, ink: ink.light, path: "M3.5 17V10.5a4 4 0 0 1 8 0V17zM7.5 6.5h9a4 4 0 0 1 4 4V17h-9M12 17v4M15.5 12V8.5h2.5" },
  Fastmail: { ground: grounds.violet, ink: ink.light, path: "M13.5 3L5.5 13.5h6l-1 7.5 8-10.5h-6z" },
  GMX: { ground: grounds.navy, ink: ink.light, path: icons.globe },
  "Web.de": { ground: grounds.yellow, ink: ink.dark, path: "M12 8.3a3.7 3.7 0 1 0 0 7.4a3.7 3.7 0 1 0 0-7.4zM15.7 8.5v5a2.5 2.5 0 0 0 5 0V12a8.7 8.7 0 1 0-3.4 6.9" },
};

/** As a file. The ground goes up to the edges, because the button is round. */
export const drawingFile = ({ ground, ink, path }: Drawing) =>
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40"><path d="M0 0h40v40H0z" fill="${ground}"/><path transform="translate(8 8)" d="${path}" fill="none" stroke="${ink}" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"/></svg>`;
