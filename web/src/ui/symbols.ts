import type { IconName } from "./icons.ts";

/** What the round button of an account can show in place of its letter, in the order of the form. */
export const symbols = {
  home: "home",
  work: "work",
  people: "people",
  family: "family",
  school: "school",
  shop: "shop",
  travel: "travel",
  money: "money",
  health: "health",
  sport: "sport",
  music: "music",
  star: "starred",
  globe: "globe",
  letter: "envelope",
  tool: "tool",
  leaf: "leaf",
  gmail: "plane",
  outlook: "panes",
  posteo: "sprout",
  mailboxorg: "postbox",
  fastmail: "bolt",
  gmx: "compass",
  webde: "sign",
} satisfies Record<string, IconName>;

/** The drawing for a name. Undefined for the letter, also if a newer server has a name that this page does not know. */
export const drawingOf = (symbol: string | undefined): IconName | undefined => (symbol && Object.hasOwn(symbols, symbol) ? symbols[symbol as keyof typeof symbols] : undefined);
