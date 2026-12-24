// Texts in a small part of ICU MessageFormat: {placeholders}, plural and select.
// internal/locale/message.go reads the same, and both are tested with
// web/locales/testdata.json.

/** How a message uses an argument. Only that of a plural has to be a number. */
export type ArgKind = "text" | "select" | "plural";
export type Args = Record<string, string | number>;
export type Message = { parts: Part[]; args: Map<string, ArgKind> };
type Part = string | { name: string; kind: ArgKind; cases: Map<string, Part[]> };

const categories = ["zero", "one", "two", "few", "many", "other"];

/** Reads a message, and throws if there is a mistake in it. */
export function parse(input: string): Message {
  let at = 0;
  const args = new Map<string, ArgKind>();

  /** Up to the end, or the brace that closes it. number is what "#" stands for. */
  function message(number: string | undefined, nested: boolean): Part[] {
    const parts: Part[] = [];
    let text = "";
    const add = (part: Part) => {
      if (text) {
        parts.push(text);
        text = "";
      }
      parts.push(part);
    };
    const end = () => (text ? [...parts, text] : parts);
    while (at < input.length) {
      const c = input[at++];
      if (c === "'") {
        text += apostrophe(number !== undefined);
      } else if (c === "#" && number !== undefined) {
        add({ name: number, kind: "text", cases: new Map() });
      } else if (c === "{") {
        add(argument(number));
      } else if (c === "}") {
        if (!nested) {
          throw new Error("there is a } without its {");
        }
        return end();
      } else {
        text += c;
      }
    }
    if (nested) {
      throw new Error("a { is not closed");
    }
    return end();
  }

  /**
   * What follows one. Two stand for one, and one in front of a character with a
   * meaning takes that away, up to the next one.
   */
  function apostrophe(inPlural: boolean): string {
    const next = input[at];
    if (next === "'") {
      at++;
      return "'";
    }
    if (next !== "{" && next !== "}" && !(next === "#" && inPlural)) {
      return "'";
    }
    let text = "";
    while (at < input.length) {
      const c = input[at++];
      if (c === "'") {
        if (input[at] !== "'") {
          break;
        }
        at++;
      }
      text += c;
    }
    return text;
  }

  const skip = (pattern: RegExp) => {
    pattern.lastIndex = at;
    const found = pattern.exec(input)![0];
    at += found.length;
    return found;
  };
  /** Up to a space, a comma or a brace. */
  const word = () => {
    skip(/[ \t\r\n]*/y);
    const found = skip(/[^ \t\r\n,{}]*/y);
    skip(/[ \t\r\n]*/y);
    return found;
  };
  const take = (c: string) => input[at] === c && !!++at;

  /** What follows after a {. */
  function argument(number: string | undefined): Part {
    const name = word();
    if (!/^[A-Za-z_][A-Za-z0-9_]*$/.test(name)) {
      throw new Error(`"${name}" is no name for a placeholder`);
    }
    const cases = new Map<string, Part[]>();
    if (take("}")) {
      use(name, "text");
      return { name, kind: "text", cases };
    }
    if (!take(",")) {
      throw new Error(`{${name} is not closed`);
    }
    const kind = word();
    if ((kind !== "plural" && kind !== "select") || !take(",")) {
      throw new Error(`{${name}} can only be followed by plural or select, and their cases`);
    }
    use(name, kind);
    for (let key = word(); key; key = word()) {
      if (kind === "plural" && !/^=\d{1,9}$/.test(key) && !categories.includes(key)) {
        throw new Error(`{${name}} has the unknown plural "${key}"`);
      }
      if (cases.has(key)) {
        throw new Error(`{${name}} has "${key}" twice`);
      }
      if (!take("{")) {
        throw new Error(`{${name}} has no text for "${key}"`);
      }
      cases.set(key, message(kind === "plural" ? name : number, true));
    }
    if (!take("}")) {
      throw new Error(`{${name} is not closed`);
    }
    if (!cases.has("other")) {
      throw new Error(`{${name}} needs a text for "other"`);
    }
    return { name, kind, cases };
  }

  /** Remembers the strictest kind. */
  function use(name: string, kind: ArgKind) {
    const old = args.get(name);
    if (!old || old === "text" || kind === "plural") {
      args.set(name, kind);
    }
  }

  return { parts: message(undefined, false), args };
}

/** Fills in the values, and throws if one is missing. */
export function format({ parts }: Message, language: string, args: Args): string {
  return parts
    .map((part): string => {
      if (typeof part === "string") {
        return part;
      }
      const { name, kind, cases } = part;
      if (!Object.hasOwn(args, name)) {
        throw new Error(`{${name}} has no value`);
      }
      const value = args[name];
      if (kind === "text") {
        return String(value);
      }
      let chosen = cases.get(String(value));
      if (kind === "plural") {
        if (typeof value !== "number") {
          throw new Error(`{${name}} has to be a number`);
        }
        chosen = cases.get(`=${value}`) ?? cases.get(plurals(language).select(value));
      }
      return format({ parts: chosen ?? cases.get("other")!, args: new Map() }, language, args);
    })
    .join("");
}

const rules = new Map<string, Intl.PluralRules>();

function plurals(language: string): Intl.PluralRules {
  let found = rules.get(language);
  if (!found) {
    found = new Intl.PluralRules(language);
    rules.set(language, found);
  }
  return found;
}

/**
 * Why a translation cannot take the place of an English text, or "". A number
 * may be shown without its plural, but not the other way round.
 */
export function misfit(english: Message, translated: Message): string {
  for (const [name, kind] of translated.args) {
    const original = english.args.get(name);
    if (!original) {
      return `{${name}} is not in the English text`;
    }
    if (kind === "plural" && original !== "plural") {
      return `{${name}} is no number in the English text, so it can have no plural`;
    }
  }
  return "";
}
