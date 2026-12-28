import type { DAVSettings, MailSettings } from "./api";
import type { Texts } from "./i18n";

type ServerSettings = Omit<MailSettings, "email" | "username" | "saveDrafts">;

export type Preset = {
  /** Empty for any other provider. */
  name: string;
  /** What people need to know before their password works. */
  hint?: keyof Texts["account"]["hints"];
  /** Id of the OAuth provider that can replace the password. */
  oauth?: string;
  /** The provider accepts no passwords at all. */
  oauthOnly?: boolean;
  servers: ServerSettings;
  /**
   * Where its calendars and contacts are. Only where the provider's own documentation says so, with a link: the others
   * are found by asking them, see dav/find.go.
   */
  dav?: Pick<DAVSettings, "address" | "contactsAddress">;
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

/** Providers with rules of their own about the addresses to send from. */
export function senderRules(smtpHost: string): keyof Texts["senders"]["rules"] | undefined {
  if (/^smtp\.(gmail|googlemail)\.com$/.test(smtpHost)) {
    return "gmail";
  }
  return /^(smtp-mail\.outlook|smtp\.office365|outlook\.office365)\.com$/.test(smtpHost) ? "microsoft" : undefined;
}

export const presets: Preset[] = [
  { name: "", servers: servers("", "") },
  {
    name: "Gmail",
    oauth: "google",
    hint: "google",
    servers: servers("imap.gmail.com", "smtp.gmail.com", "tls", false),
  },
  {
    name: "Outlook.com / Microsoft 365",
    oauth: "microsoft",
    oauthOnly: true,
    hint: "microsoft",
    servers: servers("outlook.office365.com", "smtp-mail.outlook.com", "starttls", false),
  },
  { name: "Posteo", servers: servers("posteo.de", "posteo.de") },
  { name: "mailbox.org", servers: servers("imap.mailbox.org", "smtp.mailbox.org") },
  {
    name: "Fastmail",
    hint: "appPassword",
    servers: servers("imap.fastmail.com", "smtp.fastmail.com"),
    // https://www.fastmail.com/help/articles/1500000278342 ("Server names and ports")
    dav: { address: "https://caldav.fastmail.com/", contactsAddress: "https://carddav.fastmail.com/" },
  },
  { name: "GMX", hint: "imapFirst", servers: servers("imap.gmx.net", "mail.gmx.net") },
  { name: "Web.de", hint: "imapFirst", servers: servers("imap.web.de", "smtp.web.de", "starttls") },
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
