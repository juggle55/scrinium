// The languages of the interface. Their texts are in web/locales; see
// docs/translating.md. English is part of the frontend, the others come from the
// server when they are needed.

import source from "../../locales/en.json" with { type: "json" };
import type { Locale, ServerText } from "../apiTypes.ts";
import type { Texts } from "./keys.ts";
import { format, misfit, parse, type Args, type Message } from "./message.ts";

export type { Texts } from "./keys.ts";

type Content = { [key: string]: unknown };

const isObject = (value: unknown): value is Content => typeof value === "object" && value !== null && !Array.isArray(value);

/** A text of the server by its code. */
type ServerTexts = Map<string, Message>;
type Loaded = { texts: Texts; server: ServerTexts };

/**
 * Puts the texts of a language where t has them. What it lacks, or what does
 * not fit, stays English. A text that needs values becomes a function.
 */
function build(code: string, content: Content): Loaded {
  const read = (text: unknown, original: Message) => {
    try {
      const message = typeof text === "string" ? parse(text) : undefined;
      return message && !misfit(original, message) ? message : undefined;
    } catch {
      return undefined;
    }
  };
  function walk(english: Content, translated: unknown): Content {
    const here = isObject(translated) ? translated : {};
    return Object.fromEntries(
      Object.entries(english).map(([key, value]) => {
        const own = Object.hasOwn(here, key) ? here[key] : undefined;
        if (typeof value !== "string") {
          return [key, isObject(value) ? walk(value, own) : value];
        }
        const original = parse(value);
        const message = read(own, original);
        const say = (args: Args) => (message ? format(message, code, args) : format(original, "en", args));
        return [key, original.args.size > 0 ? say : say({})];
      }),
    );
  }
  const { meta: _meta, server: english, recognize: _recognize, ...interfaceTexts } = source;
  const server: ServerTexts = new Map();
  for (const [key, text] of Object.entries(isObject(content.server) ? content.server : {})) {
    const original = Object.hasOwn(english, key) ? parse(english[key as keyof typeof english]) : undefined;
    const message = original && read(text, original);
    if (message) {
      server.set(key, message);
    }
  }
  return { texts: walk(interfaceTexts, content) as Texts, server };
}

const loaded = new Map<string, Loaded>([["en", build("en", source)]]);

/** Makes a language ready for use, as it came from the server. */
export function addLanguage(code: string, content: unknown) {
  loaded.set(code, build(code, isObject(content) ? content : {}));
}

export const hasLanguage = (code: string) => loaded.has(code);

/** The language in use. */
export let language = "en";
/** For dates and numbers. */
export let locale = "en";
/**
 * All texts in that language. Read them while rendering or when something
 * happens, never into a constant of a module: the language can change.
 */
export let t: Texts = loaded.get("en")!.texts;

/** What was chosen, or with "" the first language the browser prefers that there is. */
export function pickLanguage(chosen: string, preferred: readonly string[], available: readonly Locale[]): string {
  const codes = new Map(available.map(({ code }) => [code.toLowerCase(), code]));
  const find = (wanted: string) => {
    // "pt-BR" is there as such, or as "pt".
    for (let code = wanted.toLowerCase(); code; code = code.slice(0, Math.max(code.lastIndexOf("-"), 0))) {
      if (codes.has(code)) {
        return codes.get(code);
      }
    }
  };
  return (chosen && find(chosen)) || preferred.map(find).find(Boolean) || "en";
}

/** Switches to a language that was added before. */
export function setLanguage(code: string, preferred: readonly string[]) {
  language = loaded.has(code) ? code : "en";
  // Dates look as they do where the user is, for example "en-DE". Browsers
  // that do not know a combination take the language alone.
  const region = preferred.map((l) => /-([A-Z]{2}|\d{3})\b/i.exec(l)?.[1]).find(Boolean);
  // A language that belongs to a region, such as "pt-BR", keeps it.
  locale = region && !/-([A-Z]{2}|\d{3})$/i.test(language) ? `${language}-${region.toUpperCase()}` : language;
  t = loaded.get(language)!.texts;
}

/** What the server says, translated if it has a code. It comes in English. */
export function say(text: ServerText = []): string {
  const { server } = loaded.get(language)!;
  return text
    .map((s) => {
      const message = s.code && language !== "en" ? server.get(s.code) : undefined;
      try {
        return message ? format(message, language, s.values ?? {}) : s.text;
      } catch {
        return s.text; // a server of another version passes other values
      }
    })
    .join(" ");
}

/** What calendars, lists of tasks and address books need. */
export type CollectionTexts = Pick<
  Texts["calendar"],
  "create" | "change" | "changeOne" | "name" | "save" | "remove" | "removeText" | "typeName" | "removeForGood" | "removed" | "readOnly" | "readOnlyNote" | "serverReadOnly"
>;
