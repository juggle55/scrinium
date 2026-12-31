// The areas of the settings, in their order. This file needs nothing of the browser.
//
// A new one is an entry here, its page in SettingsPage.tsx, and its texts under "areas" in
// web/locales. The compiler asks for the last two.

import type { User } from "../apiTypes.ts";
import type { IconName } from "../ui/icons.ts";

export type AreaId = "accounts" | "mail" | "calendar" | "appearance" | "notifications" | "shared" | "security" | "encryption" | "users" | "advanced" | "app" | "about";

export type Area = {
  /** Also the last part of its address. */
  id: AreaId;
  icon: IconName;
  /** Who sees it, if not everyone. */
  sees?: (user: User) => boolean;
};

export const areas: Area[] = [
  { id: "accounts", icon: "envelope" },
  { id: "mail", icon: "compose" },
  { id: "calendar", icon: "calendar" },
  { id: "appearance", icon: "appearance" },
  { id: "notifications", icon: "bell" },
  { id: "shared", icon: "shared" },
  { id: "security", icon: "security" },
  { id: "encryption", icon: "lock" },
  { id: "users", icon: "users", sees: (user) => user.admin },
  { id: "advanced", icon: "tool" },
  { id: "app", icon: "device" },
  { id: "about", icon: "about" },
];

/** Those that a user sees. */
export const areasOf = (user: User, all = areas) => all.filter(({ sees }) => sees?.(user) ?? true);

export const areaPath = (id: AreaId) => `/settings/${id}`;
/** Its entry with the form, or that for a new one. */
export const accountPath = (id: number | "new") => `${areaPath("accounts")}/${id}`;
export const userPath = (id: number | "new") => `${areaPath("users")}/${id}`;
export const sendersPath = (id: number) => `${accountPath(id)}/senders`;
export const rulesPath = (id: number) => `${accountPath(id)}/rules`;
