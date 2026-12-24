// The languages of the interface. docs/architecture.md tells how to add one.

import type { Language, ServerText } from "../apiTypes.ts";
import { de } from "./de.ts";
import { en, type Texts } from "./en.ts";
import { serverGerman } from "./server.de.ts";

export type { CollectionTexts } from "./en.ts";

export type Translated = Exclude<Language, "">;

const languages: Record<Translated, { texts: Texts; server?: Record<string, string> }> = {
  en: { texts: en }, // the server sends its texts in English
  de: { texts: de, server: serverGerman },
};

/** Languages by their own names, for choosing one. */
export const names: Record<Translated, string> = { de: "Deutsch", en: "English" };

/** The language in use. */
export let language: Translated = "en";
/** For dates and numbers. */
export let locale = "en";
/**
 * All texts in that language. Read them while rendering or when something
 * happens, never into a constant of a module: the language can change.
 */
export let t: Texts = en;

/** With "", takes the first language the browser prefers that there is. */
export function setLanguage(chosen: Language, preferred: readonly string[]) {
  const available = preferred.map((l) => l.split("-")[0].toLowerCase()).find((l) => Object.hasOwn(languages, l));
  language = chosen || ((available ?? "en") as Translated);
  // Dates look as they do where the user is, for example "en-DE". Browsers
  // that do not know a combination take the language alone.
  const region = preferred.map((l) => /-([A-Z]{2}|\d{3})\b/i.exec(l)?.[1]).find(Boolean);
  locale = region ? `${language}-${region.toUpperCase()}` : language;
  t = languages[language].texts;
}

/** What the server says, translated if it has a code. */
export function say(text: ServerText = []): string {
  const { server } = languages[language];
  return text
    .map((s) => {
      const template = server && s.code && Object.hasOwn(server, s.code) ? server[s.code] : undefined;
      return template?.replace(/\{(\w+)\}/g, (_, name: string) => s.values?.[name] ?? "") ?? s.text;
    })
    .join(" ");
}
