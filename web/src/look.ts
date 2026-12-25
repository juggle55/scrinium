// The theme and light or dark. web/public/theme.js shows it before the app starts and
// keeps it on the device; here is what the app tells it.

import type { Preferences, User } from "./apiTypes";

export type Look = Pick<Preferences, "theme"> & { mode: Preferences["colorMode"] };

declare global {
  interface Window {
    /** From theme.js. null makes the device forget it. */
    scriniumLook?: (look: Look | null) => void;
  }
}

/**
 * What to tell theme.js. undefined: nothing, because it is not known yet who is
 * logged in, or what they have chosen. null: nobody is logged in.
 */
export function lookOf(user: User | null | undefined, preferences: Preferences | undefined): Look | null | undefined {
  if (user === null) {
    return null;
  }
  return user && preferences && { theme: preferences.theme, mode: preferences.colorMode };
}
