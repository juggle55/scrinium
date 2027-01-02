// The start of the demo: Scrinium without a server, with the made-up API in the page itself. Everything is
// gone after a reload, and nothing leaves the browser. See docs/demo.md and vite.demo.config.ts.

import "./demoClock.ts"; // before everything that looks at the clock
import { fakeApi } from "./fakeApi.ts";
import { answerInPage } from "./demoServer.ts";
import { welcome } from "./demoWelcome.ts";

const language = navigator.language.toLowerCase().startsWith("de") ? "de" : "en";

answerInPage(
  fakeApi({
    language,
    dark: window.matchMedia("(prefers-color-scheme: dark)").matches,
    version: import.meta.env.VITE_DEMO_VERSION as string,
    schemaVersion: Number(import.meta.env.VITE_DEMO_SCHEMA),
    // As in the pictures of the README.
    tasks: true, icons: ["home", "work", "people"], sharedMail: true, sharedIcon: "music",
  }),
);
// With the styles of the app.
void import("../main.tsx").then(() => welcome(language));
