import type { DAVSettings, FoundMailServer, MailSettings } from "./api";
import type { Texts } from "./i18n";

type ServerSettings = Omit<MailSettings, "email" | "username" | "saveDrafts">;

/** What people have to do at their provider, with the page where it is done or explained. */
export type Step = { text: keyof Texts["account"]["steps"]; link?: { to: string; label: keyof Texts["account"]["stepLinks"] } };

export type Preset = {
  /** Empty for any other provider. */
  name: string;
  /** Whether an address belongs to it, by its domain in small letters. */
  domains?: RegExp;
  /** The hosts that receive its mail, also for the domains of its customers. */
  exchangers?: RegExp;
  /** What has to be done before a password works. The pages are those of the provider's own documentation. */
  steps?: Step[];
  /** The normal password does not work, only one for programs. */
  appPassword?: boolean;
  /** Id of the OAuth provider that can replace the password. */
  oauth?: string;
  /** The provider accepts no passwords at all. */
  oauthOnly?: boolean;
  /** What has to be done before signing in there. */
  signInSteps?: Step[];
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

const paste: Step = { text: "pasteAppPassword" };

export const presets: Preset[] = [
  { name: "", servers: servers("", "") },
  {
    name: "Gmail",
    domains: /^(gmail|googlemail)\.com$/,
    exchangers: /(^|\.)(google|googlemail)\.com$/,
    oauth: "google",
    appPassword: true,
    steps: [
      // https://support.google.com/accounts/answer/185839
      { text: "googleTwoStep", link: { to: "https://myaccount.google.com/signinoptions/two-step-verification", label: "googleTwoStep" } },
      // https://support.google.com/accounts/answer/185833
      { text: "googleAppPassword", link: { to: "https://myaccount.google.com/apppasswords", label: "googleAppPassword" } },
      paste,
    ],
    servers: servers("imap.gmail.com", "smtp.gmail.com", "tls", false),
  },
  {
    name: "Outlook.com / Microsoft 365",
    domains: /^(outlook|hotmail|live|msn)\.(com|[a-z]{2}|com?\.[a-z]{2})$/, // some have a country, such as outlook.de
    exchangers: /\.(protection\.outlook\.com|mx\.microsoft)$/,
    oauth: "microsoft",
    oauthOnly: true,
    signInSteps: [
      { text: "outlookImap", link: { to: "https://support.microsoft.com/office/pop-imap-and-smtp-settings-for-outlook-com-d088b986-291d-42b8-9564-9c414e2aa040", label: "how" } },
      { text: "thenSignIn" },
    ],
    servers: servers("outlook.office365.com", "smtp-mail.outlook.com", "starttls", false),
  },
  { name: "Posteo", domains: /^posteo\.[a-z]+(\.[a-z]+)?$/, exchangers: /\.posteo\.de$/, servers: servers("posteo.de", "posteo.de") },
  { name: "mailbox.org", domains: /^mailbox\.org$/, exchangers: /\.mailbox\.org$/, servers: servers("imap.mailbox.org", "smtp.mailbox.org") },
  {
    name: "Fastmail",
    domains: /^fastmail\.(com|fm)$/, // the many others are known by their exchangers
    exchangers: /\.messagingengine\.com$/,
    appPassword: true,
    steps: [{ text: "fastmailAppPassword", link: { to: "https://www.fastmail.com/help/articles/360058752854/", label: "how" } }, paste],
    servers: servers("imap.fastmail.com", "smtp.fastmail.com"),
    // https://www.fastmail.com/help/articles/1500000278342 ("Server names and ports")
    dav: { address: "https://caldav.fastmail.com/", contactsAddress: "https://carddav.fastmail.com/" },
  },
  {
    name: "GMX",
    domains: /^gmx\.(net|de|at|ch)$/, // gmx.com has other servers
    steps: [{ text: "gmxImap", link: { to: "https://hilfe.gmx.net/pop-imap/einschalten.html", label: "how" } }, { text: "maybeAppPassword" }],
    servers: servers("imap.gmx.net", "mail.gmx.net"),
  },
  {
    name: "Web.de",
    domains: /^web\.de$/,
    steps: [{ text: "webdeImap", link: { to: "https://hilfe.web.de/pop-imap/einschalten.html", label: "how" } }, { text: "maybeAppPassword" }],
    servers: servers("imap.web.de", "smtp.web.de", "starttls"),
  },
  {
    name: "iCloud",
    domains: /^(icloud|me|mac)\.com$/,
    exchangers: /\.mail\.icloud\.com$/,
    appPassword: true,
    steps: [{ text: "appleAppPassword", link: { to: "https://support.apple.com/102654", label: "how" } }, paste],
    servers: servers("imap.mail.me.com", "smtp.mail.me.com", "starttls"), // https://support.apple.com/102525
  },
];

/** The domain of an address, or nothing as long as it has none. */
export const domainOf = (email: string): string => /@([^@\s]+\.[^@\s.]{2,})$/.exec(email.trim())?.[1].toLowerCase() ?? "";

/** Whose address this is, as an index into the presets. 0 is anyone else. */
export function presetOf(email: string): number {
  const domain = domainOf(email);
  return Math.max(0, presets.findIndex((p) => p.domains?.test(domain)));
}

/** Who runs the mail of a domain, from what its name server says: by where mail arrives, or by the server that it names. */
export function presetBehind({ exchangers, imap }: FoundMailServer): number {
  const receives = (host: string) => presets.findIndex((p) => p.exchangers?.test(host));
  return Math.max(0, exchangers.map(receives).find((i) => i > 0) ?? presets.findIndex((p) => p.name && p.servers.imapHost === imap?.host));
}

const isGmail = (imapHost: string) => /^imap\.(gmail|googlemail)\.com$/.test(imapHost);

/** Google shows app passwords in four groups, and the spaces between them do not belong to it. Those of others may have spaces. */
export function cleanPassword(imapHost: string, password: string): string {
  const joined = password.replace(/\s/g, "");
  return isGmail(imapHost) && /^\s*[a-z]{4}(\s[a-z]{4}){3}\s*$/i.test(password) ? joined : password;
}

/** Google's app passwords are 16 letters, so anything else is likely to be the normal password, which should not go anywhere. */
export const isNoAppPassword = (imapHost: string, password: string) => isGmail(imapHost) && password !== "" && !/^[a-z]{16}$/i.test(cleanPassword(imapHost, password));

/** The OAuth provider that an IMAP server belongs to. */
export function oauthProvider(imapHost: string): string | undefined {
  const host = imapHost === "imap.googlemail.com" ? "imap.gmail.com" : imapHost;
  return presets.find((p) => p.oauth && p.servers.imapHost === host)?.oauth;
}

export const microsoft = presets.findIndex((p) => p.oauth === "microsoft");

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
