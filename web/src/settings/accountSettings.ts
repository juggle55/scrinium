// What the form for an account works with. This file needs nothing of the browser.

import type { Account, AccountSettings, DAVSettings, MailSettings } from "../apiTypes.ts";

/** Pausing is a button in the list, and the form leaves it as it is. */
export type Settings = Omit<AccountSettings, "enabled">;

export type Has = "mail" | "dav" | "both";
export const hasOf = (a: Pick<AccountSettings, "mail" | "dav">): Has => (a.mail && a.dav ? "both" : a.dav ? "dav" : "mail");

/** Without what the server only tells. */
export function mailOf(a: Account): MailSettings | undefined {
  if (!a.mail) {
    return undefined;
  }
  const { hasPassword: _, authMethod: _a, provider: _p, needsSignIn: _n, senders: _s, authServer: _as, hasRules: _h, autoReply: _r, ...settings } = a.mail;
  return settings;
}

export function davOf(a: Account): DAVSettings | undefined {
  if (!a.dav) {
    return undefined;
  }
  const { hasPassword: _, ...settings } = a.dav;
  return settings;
}

/** The server leaves out what is as usual. */
const differ = (a: unknown, b: unknown) => JSON.stringify(a || undefined) !== JSON.stringify(b || undefined);
export const same = (a: object, b: object): boolean =>
  [...new Set([...Object.keys(a), ...Object.keys(b)])].every((key) => !differ((a as Record<string, unknown>)[key], (b as Record<string, unknown>)[key]));

const mailConnection = ["imapHost", "imapPort", "imapSecurity", "smtpHost", "smtpPort", "smtpSecurity", "username", "sieveHost", "sievePort", "sieveSecurity"] as const;

/** Where a login for calendars and contacts goes. The administrator decides about the built-in server. */
function places(dav: DAVSettings): string[] {
  if (dav.builtin) {
    return [];
  }
  return [dav.address, dav.contactsAddress, ...(dav.alsoTo ?? [])].flatMap((address) => {
    try {
      return address ? [new URL(address.includes("://") ? address : `https://${address}`).origin] : [];
    } catch {
      return [address!];
    }
  });
}
const goesElsewhere = (now: DAVSettings, before: DAVSettings) => places(now).some((p) => !places(before).includes(p));

/** Whether the login of the mail would go somewhere else than before. Then the password is needed again; the server insists on it. */
export function mailLoginMoves(now: Settings, before: Account): boolean {
  const { mail, dav } = before;
  if (!now.mail || !mail) {
    return false;
  }
  return mailConnection.some((key) => differ(now.mail![key], mail[key])) || (!!now.dav?.mailLogin && (!dav?.mailLogin || goesElsewhere(now.dav, dav)));
}

/** The same for a login that only calendars and contacts have. */
export function davLoginMoves(now: Settings, before: Account): boolean {
  if (!now.dav || now.dav.mailLogin || !before.dav) {
    return false;
  }
  // Without mail, the login that both had stays with the calendars.
  return (before.dav.mailLogin && !!now.mail) || now.dav.username.trim() !== before.dav.username || goesElsewhere(now.dav, before.dav);
}
