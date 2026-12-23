import type { AccountSettings } from "./api";

type ServerSettings = Omit<AccountSettings, "displayName" | "email" | "color" | "username" | "enabled">;

export type Preset = {
  name: string;
  /** What people need to know before their password works. */
  hint?: string;
  /** Id of the OAuth provider that can replace the password. */
  oauth?: string;
  /** The provider accepts no passwords at all. */
  oauthOnly?: boolean;
  servers: ServerSettings;
};

function servers(
  imapHost: string,
  smtpHost: string,
  smtp: "tls" | "starttls" = "tls",
  saveSent = true,
): ServerSettings {
  return {
    imapHost,
    imapPort: 993,
    imapSecurity: "tls",
    smtpHost,
    smtpPort: smtp === "tls" ? 465 : 587,
    smtpSecurity: smtp,
    saveSent,
  };
}

const activate = "Turn on access via IMAP in the webmail's settings first.";

export const presets: Preset[] = [
  { name: "Other", servers: servers("", "") },
  {
    name: "Gmail",
    oauth: "google",
    hint: "Needs an app password, which requires 2-Step Verification. Your normal password will not work.",
    servers: servers("imap.gmail.com", "smtp.gmail.com", "tls", false),
  },
  {
    name: "Outlook.com / Microsoft 365",
    oauth: "microsoft",
    oauthOnly: true,
    hint:
      "Microsoft accepts no passwords here, only signing in on its own page. " +
      "Scrinium is not set up for that yet: its administrator finds the steps in docs/oauth.md.",
    servers: servers("outlook.office365.com", "smtp-mail.outlook.com", "starttls", false),
  },
  { name: "Posteo", servers: servers("posteo.de", "posteo.de") },
  { name: "mailbox.org", servers: servers("imap.mailbox.org", "smtp.mailbox.org") },
  {
    name: "Fastmail",
    hint: "Needs an app password. Your normal password will not work.",
    servers: servers("imap.fastmail.com", "smtp.fastmail.com"),
  },
  { name: "GMX", hint: activate, servers: servers("imap.gmx.net", "mail.gmx.net") },
  { name: "Web.de", hint: activate, servers: servers("imap.web.de", "smtp.web.de", "starttls") },
];

/** The OAuth provider that an IMAP server belongs to. */
export function oauthProvider(imapHost: string): string | undefined {
  const host = imapHost === "imap.googlemail.com" ? "imap.gmail.com" : imapHost;
  return presets.find((p) => p.oauth && p.servers.imapHost === host)?.oauth;
}

export const microsoft = presets.findIndex((p) => p.oauth === "microsoft");

/** Addresses of Outlook.com, also those with a country such as outlook.de. */
export function isOutlookAddress(email: string): boolean {
  return /@(outlook|hotmail|live|msn)\.(com|[a-z]{2}|com?\.[a-z]{2})$/i.test(email.trim());
}

/** Where users see and end the permissions they gave. */
export function permissionPage(account: { provider?: string; smtpHost: string }): string | undefined {
  // Work and school accounts are managed elsewhere.
  if (account.provider === "microsoft" && account.smtpHost === "smtp.office365.com") return "https://myapps.microsoft.com/";
  return permissionPages[account.provider ?? ""];
}

const permissionPages: Record<string, string> = {
  google: "https://myaccount.google.com/connections",
  microsoft: "https://account.microsoft.com/privacy/app-access",
};

export const colors = ["#1f4e79", "#2e7d32", "#c62828", "#6a1b9a", "#ef6c00", "#00838f", "#5d4037", "#ad1457"];
