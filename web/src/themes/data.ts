// Colours that belong to accounts, calendars and address books, not to a theme.
// Users choose them, or a server does, so the rest is calculated: a theme cannot
// know what they are.

import { luminance, over, parse, readableOn, shade } from "./color.ts";

/** To choose from: terracotta, sky, ochre, plum, sage, teal. White can be read on each. */
export const palette = ["#b5473a", "#3f6e9e", "#8a5f0e", "#7a4e86", "#4e7a4a", "#2e7470"];

/** Mail, calendar and contacts on the pages in front, in the order of the strips in the icon, but darker. White icons are on them in every theme. */
export const compartments = { mail: palette[0], calendar: palette[2], contacts: palette[1] };

/** Grounds of our own drawings for mail providers, and what is drawn on them. Close to the colours that people know, but none of theirs. */
export const providerGrounds = { red: "#bf4233", blue: "#2563a8", green: "#2f7a52", olive: "#5b7420", violet: "#5450a0", navy: "#24407f", yellow: "#eec23c" };
export const providerInk = { light: "#ffffff", dark: "#2b2a26" };

/** For the next account or calendar: one that is not in use yet, otherwise in turn. */
export const nextColor = (used: string[]) => palette.find((c) => !used.some((u) => u.toLowerCase() === c)) ?? palette[used.length % palette.length];

/** For calendars without a colour. */
const unknown = "#1f4e79";
/** For events that were cancelled. */
export const cancelled = "#a1a1aa";

/**
 * The colour of a calendar and the better readable of black and white on it.
 * Transparency is dropped, because it would make the contrast depend on what
 * is behind.
 */
export function filled(color: string): { backgroundColor: string; color: string } {
  const backgroundColor = parse(color) ? color.slice(0, 7) : unknown;
  return { backgroundColor, color: readableOn(backgroundColor) };
}

/** Initials on the colour of an account or a person. */
export const onButton = "#ffffff";

export type Shades = {
  /** Behind white initials: the colour itself, darker if white could not be read on it. */
  button: string;
  dot: string;
  tag: { backgroundColor: string; color: string };
};

/** How much of the colour is behind the name of an account. */
export const tagShare = 0.15;

/** What a theme says about where the colours of accounts are shown. */
export type Surroundings = {
  /** The surfaces of pages, and those behind chosen rows and in the rail. */
  pages: string[];
  chosen: string[];
  /** The surface of an open message, where the tag is. */
  read: string;
  /** For poor sight: everything has to stand out more. */
  clear: boolean;
};

/** An account's colour behind its initials, as a dot and in its tag, so that both can be seen in the theme. The tag is small, so it gets more than the 4.5:1 for text. */
export function shades(color: string, { pages, chosen, read, clear }: Surroundings): Shades {
  const dark = luminance(read) < 0.18;
  const least = clear ? 4.5 : 3;
  // On dark surfaces 3:1 is dull, and there is room for more.
  const dot = shade(shade(color, pages, dark ? 4.5 : least), [...pages, ...chosen], least);
  const base = dark ? dot : color;
  const backgroundColor = over(base, tagShare, read);
  return { button: shade(color, [onButton], clear ? 7 : 4.5), dot, tag: { backgroundColor, color: shade(base, [backgroundColor], clear ? 7 : 6) } };
}
