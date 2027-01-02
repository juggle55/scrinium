// An API with made-up data, for tests and pictures of the pages in a real browser. It
// remembers what is done with messages, and knows only as much as the pages ask for.

import { readFileSync } from "node:fs";
import type {
  Account, AccountChange, AccountIcon, AccountOrder, AccountStatus, AccountTestResult, ActionRequest, ActionResults, AuthServer, BirthdaySettings, Calendar, CalendarServerOf, MailServerOf, ContactDetails, ContactGroup,
  ContactMessage, ConversationMessage, CreatedFolder, CurrentImport, DAVAccountStatus, DAVSettings, Draft, DraftContent, DraftSummary, DuplicateContacts, EndedShare, FolderContents,
  FolderLimit, FolderMarked, FolderPlace, FolderProgress, FolderToEmpty, FolderUnmark, FoundCalendarServer, FoundMailServer, FoundEvents, Locale, LoginEntry, Mailbox, Message, MessageDetail, MessagePage,
  Confirmation, KeyOffer, NewAccount, Protection, NewPasskeyRequest, NewSender, NewTag, NewTemplate, Newsletter, NotificationSettings, OtherUser, OutboxItem, PasskeySettings, PasswordChange, Preferences,
  ReceivedShare, RenamedFolder, RichText, Role, SearchRequest, SendRequest, SendResponse, Sender, SenderChange, ServerText, Share, ShareChange, ShareLogEntry, Sharing,
  SignInResponse, SignInResult, Status, Tag, TagList, TagOrder, Template, UnsubscribeAnswer, UnsubscribeRequest, Upload, View, ViewSummary,
} from "../apiTypes.ts";
import { withMail } from "../accounts.ts";
import { startOfDay } from "../calendar/dates.ts";
import { views } from "../place.ts";
import { palette } from "../themes/data.ts";
import { fakeCalendar, moment } from "./fakeCalendar.ts";
import { fakeContacts } from "./fakeContacts.ts";
import { asNull, day, hour, more, now, Refused, refused, sample, text, type Stored } from "./fakeData.ts";
import { fakeDuplicates } from "./fakeDuplicates.ts";
import { fakeGroups } from "./fakeGroups.ts";
import { fakeKeys } from "./fakeKeys.ts";
import { fakeLater } from "./fakeLater.ts";
import { fakeRules, type RuleOptions } from "./fakeRules.ts";
import { fakeTasks, placeOf, refOf } from "./fakeTasks.ts";
import { fakeUsers } from "./fakeUsers.ts";

// Of node:http, only what is needed: there are no types for Node here.
type Request = { method?: string; url?: string; headers: Record<string, unknown>; on: (event: "data" | "end", listener: (part: { toString(): string }) => void) => void };
type Response = {
  setHeader: (name: string, value: string) => void;
  writeHead: (status: number, headers?: Record<string, string>) => Response;
  write: (text: string) => void;
  /** Ends the connection without an answer. */
  destroy: () => void;
  end: (text?: string) => void;
  on: (event: "close", listener: () => void) => void;
};

export type Options = {
  language?: string;
  theme?: string;
  dark?: boolean;
  /** How many accounts there are, up to 3. */
  accounts?: number;
  /** Accounts by their id. */
  paused?: number[];
  readOnly?: number[];
  stopped?: number[];
  /** Accounts whose password the server cannot read. */
  withoutPassword?: number[];
  /** Accounts whose user has not said yet which name others see. */
  nameless?: number[];
  /** The accounts that are signed in at Google. */
  google?: number[];
  /** The server has a key for passwords and notifications. */
  secretKey?: boolean;
  /** How the sign-in ended that the browser comes back from. */
  signedIn?: "well" | "badly";
  /** Accounts at Microsoft, where users sign in with a code, and how that ends once it was entered. */
  microsoft?: { accounts?: number[]; ends: "well" | "badly" };
  /** Whose images are loaded without asking. */
  imageSenders?: string[];
  /** Passkeys are changed only after a confirmation. */
  confirmFirst?: boolean;
  /** Robin needs a code after the password. It is 123456. */
  twoSteps?: boolean;
  /** There can be no passkeys at this address. */
  noPasskeys?: boolean;
  /** One of the passkeys may have a copy. */
  copiedPasskey?: boolean;
  /** The names of the administrators who can log in. Robin is logged in. */
  admins?: string[];
  /** Their names, and who else there is: "locked", or "invited". */
  users?: Record<string, "" | "locked" | "invited">;
  /** The backups that Scrinium makes: "off", none yet, "made", or the last one "failed". */
  /** Robin's key for encrypted mail. Its passphrase is "correct horse battery". */
  keys?: "locked" | "unlocked";
  /** Addresses whose keys Robin has. */
  otherKeys?: string[];
  /** Messages that are encrypted or signed. "locked" is one that can be read once the key is open. */
  protections?: Record<number, Protection>;
  /** Messages with the key of their sender. */
  offers?: Record<number, KeyOffer>;
  backups?: "off" | "none" | "made" | "failed";
  /** The server knows its address, so there can be invitations. */
  publicUrl?: boolean;
  /** What others share with Robin. */
  received?: ReceivedShare[];
  /** Among that are the mail of Anna, to change, and a folder of Tom, to read. */
  sharedMail?: boolean;
  /** The icons of the accounts, one after the other. Also names that only a newer server knows. */
  icons?: AccountIcon[];
  /** That of the account that anna shares. */
  sharedIcon?: AccountIcon;
  /** Who has something of Robin already, by "kind/id". */
  shares?: Record<string, Share[]>;
  /** What is not shared any more because of another program. */
  endedShares?: EndedShare[];
  /** What others have changed, everywhere. */
  shareLog?: ShareLogEntry[];
  /** Anna shares a calendar and an address book to change, and Tom a calendar to read. */
  sharedCalendars?: boolean;
  /** There are two lists with tasks. "shared" means one of Tom, too, which can only be read. */
  tasks?: boolean | "shared";
  /** So many more in the first list. */
  manyTasks?: number;
  /** Something was put away, and something waits for an answer. */
  later?: boolean;
  /** Rules and the holiday reply, which are on the mail server. */
  sieve?: RuleOptions;
  /** Rules that name a folder do not follow when it gets another name. */
  rulesStay?: boolean;
  /** The id of the list that messages come from, by their id. */
  lists?: Record<number, string>;
  /** Nobody is logged in at first. */
  loggedOut?: boolean;
  /** There is no user yet, and this is the code for the first one. */
  setupCode?: string;
  /** Whoever tries a password or an invitation has to wait. */
  tooManyAttempts?: boolean;
  /** Requests that fail, such as "PATCH /preferences". */
  failing?: string[];
  /** Messages in HTML have images from elsewhere. */
  remoteImages?: boolean;
  /** Very long names, addresses and subjects. */
  long?: boolean;
  conversations?: boolean;
  /** New messages start with formatted text. */
  formatting?: boolean;
  /** This browser gets notifications. */
  notified?: boolean;
  /** Whether there is an account with calendars and contacts. */
  login?: boolean;
  /** Only the events with these ids. */
  events?: number[];
  hiddenCalendars?: number[];
  /** The calendar server refuses the login that worked before. */
  calendarStopped?: boolean;
  /** The user has another account with calendars and contacts, on a server of their own. */
  ownServer?: "works" | "stopped";
  /** Each account has mail, calendars and contacts, in place of one of its own for these. */
  allInOne?: boolean;
  /** There is no built-in calendar server, or the user has not connected to it yet. */
  builtinServer?: "none" | "unused";
  /** Address books by their id that can only be read. */
  readOnlyBooks?: number[];
  /** No calendar can be changed. */
  onlyCalendarsToRead?: boolean;
  /** So many more messages in the inbox of the first account, one an hour, for a long list. */
  manyMessages?: number;
  /** So many more contacts, for a long list. */
  manyContacts?: number;
  /** Groups of contacts. With the id 0, one is only a name in its contacts. */
  groups?: Partial<ContactGroup>[];
  /** Contacts that look the same. */
  duplicates?: DuplicateContacts[];
  /** What merging says in the end. */
  merging?: { dropped?: string[]; warning?: ServerText };
  /** The tags there are, and keywords of messages by their id. noKeywords are accounts whose server keeps none. */
  tags?: Omit<Tag, "id">[];
  keywords?: Record<number, string[]>;
  noKeywords?: number[];
  /** What is in the message 1002, as the server would send it. */
  html?: string;
  /** Contacts by their id that have a photo. */
  photos?: number[];
  /** What messages say about ending them, by their id. */
  newsletters?: Record<number, Partial<Newsletter>>;
  /** The server of the newsletter does not accept one click. */
  listRefuses?: boolean;
  /** What the mail server says about senders. */
  senderCheck?: MessageDetail["senderCheck"];
  templates?: Template[];
  birthdays?: Partial<BirthdaySettings>;
  /** Calendars from an address: one that works, or one whose server does not answer any more. */
  subscribed?: "works" | "fails";
  /** The administrator lets nobody look more often. */
  minSyncMinutes?: number;
  /** What the page about Scrinium says. */
  version?: string;
  schemaVersion?: number;
  /** How often Robin wants Scrinium to look. */
  pace?: Partial<Preferences>;
  /** How many messages one request removes from a folder. */
  partSize?: number;
  /** Another program has marked messages as deleted, and the server removes all of them at once. */
  othersDeleted?: boolean;
};

const asForAll = { syncFoldersMinutes: 0, syncDavMinutes: 0 };
const unchosen = { hidden: false, inInbox: false, notify: false, remind: false };

export type FakeApi = ReturnType<typeof fakeApi>;

const builtin = "http://radicale:5232/";
/** This one keeps the data on another server, which the user has to allow. */
const keptElsewhere: ServerText = [{ code: "calendarOtherServer", values: { host: "p12.data.example.net" }, text: "This server keeps your data on p12.data.example.net. Allow Scrinium to send your login there, too." }];
const elsewhere = (dav: DAVSettings) => dav.address.includes("example.net") && !dav.alsoTo?.length;

export function fakeApi({ language = "de", theme = "", dark = false, accounts: count = 3, paused = [], readOnly = [], stopped = [], withoutPassword = [], tags: givenTags = [], keywords = {}, noKeywords = [], html: givenHtml, nameless = [], google = [], secretKey = true, signedIn, microsoft, imageSenders = [], confirmFirst = false, keys, otherKeys = [], protections = {}, offers = {}, twoSteps = false, copiedPasskey = false, noPasskeys = false, tooManyAttempts = false, admins = ["robin", "tom"], users: others = { anna: "", grandpa: "locked", lucy: "invited", tom: "" }, publicUrl = true, backups = "made", received = [{ ...unchosen, id: 1, kind: "calendar", owner: "anna", name: "Choir", permission: "read", color: palette[3], hasInbox: false }], sharedMail = false, icons = [], sharedIcon, sharedCalendars = false, shares: given = {}, endedShares = [], shareLog = [], loggedOut: out = false, setupCode = "", failing = [], remoteImages = false, long = false, conversations = true, formatting = false, notified = false, login = true, events: some, hiddenCalendars = [], calendarStopped = false, ownServer, allInOne = false, builtinServer, onlyCalendarsToRead = false, readOnlyBooks = [2], manyMessages = 0, manyContacts = 0, groups: givenGroups = [], duplicates: givenDuplicates = [], merging = {}, photos = [], partSize = 500, othersDeleted = false, newsletters = {}, listRefuses = false, senderCheck = "real", templates = [], birthdays = {}, subscribed, tasks: withTasks = false, manyTasks = 0, later: withLater = false, sieve = {}, rulesStay = false, lists = {}, minSyncMinutes = 1, version = "v0.11.0", schemaVersion = 29, pace = {} }: Options = {}) {
  const word = long ? more.word : "";
  const accounts: Account[] = sample.accounts.slice(0, count).map((a, i) => ({
    id: i + 1, name: long && i === 0 ? `${a.name} ${word}` : a.name, color: palette[a.color], icon: icons[i] ?? "", enabled: !paused.includes(i + 1), readOnly: readOnly.includes(i + 1), ...asForAll, dav: null,
    mail: {
      email: long && i === 0 ? `robin.${word.toLowerCase()}@example.org` : a.address, username: a.address, imapHost: "imap.example.org", imapPort: 993, imapSecurity: "tls", smtpHost: "smtp.example.org", smtpPort: 465, smtpSecurity: "tls", saveDrafts: true, saveSent: true,
      hasPassword: !withoutPassword.includes(i + 1) && !google.includes(i + 1) && !microsoft?.accounts?.includes(i + 1), needsSignIn: !!microsoft?.accounts?.includes(i + 1), authServer: "", hasRules: false,
      ...(microsoft?.accounts?.includes(i + 1) ? { authMethod: "xoauth2", provider: "microsoft" } : google.includes(i + 1) ? { authMethod: "xoauth2", provider: "google" } : { authMethod: "password" }),
      senders: [
        { id: (i + 1) * 10, address: a.address, name: nameless.includes(i + 1) ? "" : more.me, signature: i === 0 ? more.signature : "", main: true, default: true, needsName: nameless.includes(i + 1) },
        ...(i === 0 ? more.moreAddresses.map((address, n) => ({ id: 11 + n, address, name: more.me, signature: "", main: false, default: false, needsName: false })) : []),
      ],
    },
  }));
  const davOf = (dav: DAVSettings) => ({ ...dav, hasPassword: true, ...(dav.builtin && { address: builtin }) });
  if (allInOne) {
    accounts.forEach((a) => (a.dav = davOf({ builtin: false, address: "https://dav.example.org/", mailLogin: true, username: a.mail!.username })));
  }
  /** Whose the calendars, address books and lists of tasks are, one after the other. */
  const accountOf = (i: number) => (allInOne ? (i % accounts.length) + 1 : ownServer && i === 1 ? 91 : 90);
  if (login && !allInOne && builtinServer === undefined) {
    accounts.push({ id: 90, name: "Scrinium", color: palette[5], icon: "", enabled: true, readOnly: false, ...asForAll, mail: null, dav: davOf({ builtin: true, address: "", mailLogin: false, username: "robin" }) });
  }
  if (ownServer) {
    accounts.push({ id: 91, name: "Team", color: palette[4], icon: "", enabled: true, readOnly: false, ...asForAll, mail: null, dav: davOf({ builtin: false, address: "https://dav.example.org/", mailLogin: false, username: "robin" }) });
  }
  /** The pictures of accounts, as they came. */
  const accountPictures = new Map<number, string>();
  const pictured = (id: number, picture: string | undefined): Partial<Account> => {
    if (picture === undefined) {
      return {};
    }
    accountPictures.set(id, picture);
    return { picture: picture && `v${++lastId}` };
  };
  /** What an account has after a change. What is not mentioned stays. */
  const partsOf = (fields: Partial<AccountChange>, before: Account): Partial<Account> => ({
    ...(fields.mail && {
      mail: {
        ...(before.mail ?? { hasPassword: true, authMethod: "password", needsSignIn: false, authServer: "", hasRules: false, senders: [{ id: ++lastId, address: fields.mail.email, name: "", signature: "", main: true, default: true, needsName: true }] }),
        ...fields.mail, hasPassword: true,
      },
    }),
    ...(fields.dav && { dav: davOf({ ...fields.dav, ...(fields.dav.mailLogin && { username: (fields.mail ?? before.mail)?.username ?? "" }) }) }),
  });
  const roles: Role[] = ["inbox", "drafts", "sent", "archive", "junk", "trash"];
  const names: Record<string, string> = { inbox: "INBOX", drafts: "Drafts", sent: "Sent", archive: "Archive", junk: "Junk", trash: "Trash" };
  const mailboxes: Mailbox[] = accounts.flatMap((a) => [
    // The third account has no archive.
    ...roles.filter((role) => a.id < 3 || role !== "archive").map((role, i) => ({ id: a.id * 100 + i, accountId: a.id, name: names[role], delimiter: "/", role, unread: 0 })),
    ...(a.id === 1 ? more.ownFolders.map((name, i) => ({ id: 150 + i, accountId: 1, name, delimiter: "/", role: "" as Role, unread: 0 })) : []),
  ]);
  const box = (account: number, role: Role) => mailboxes.find((m) => m.accountId === account && m.role === role)!.id;

  let last = 1000;
  const messages: Stored[] = [];
  const add = (account: number, role: Role | number, at: number, change: Partial<Stored> & { fromName: string; subject: string }) => {
    const id = ++last;
    if (account <= count) {
      const fromAddr = change.fromAddr ?? `${change.fromName.toLowerCase().normalize("NFD").replace(/[^a-z ]/g, "").trim().replace(/ +/g, ".")}@example.org`;
      messages.push({ id, mailboxId: typeof role === "number" ? role : box(account, role), accountId: account, receivedAt: new Date(at).toISOString(), seen: true, flagged: false, hasAttachments: false, snippet: "", ...change, fromAddr });
    }
    return id;
  };
  const times = [now - 0.75 * hour, now - 1.97 * hour, now - 15 * hour, now - 17 * hour, now - 3 * day, now - 3.2 * day, now - 4 * day, now - 5 * day];
  sample.messages.forEach((m, i) => {
    add(m.account + 1, "inbox", times[i], {
      fromName: long && i === 0 ? `${m.from} ${word}` : m.from, subject: long && i === 0 ? `${m.subject} ${word}` : m.subject, snippet: m.preview, seen: !m.unread, flagged: !!m.starred, hasAttachments: !!m.attachment,
      ...(i === 0 && { fromAddr: long ? `anna.${word.toLowerCase()}@example.org` : sample.address }),
    });
  });
  for (let i = 0; i < 120; i++) {
    const { from, subject, snippet } = more.newsletter;
    add(1 + (i % 3), "inbox", now - (20 + i) * day, { fromName: `${from} ${i + 1}`, subject: `${subject} ${120 - i}`, snippet, seen: !(i % 3 === 0 && i < 15) && !(i % 3 === 1 && i < 12) });
  }
  /** The messages of the one conversation, and the draft of another program. */
  const together: number[] = [];
  let foreign = 0;
  for (const { account, folder, days, together: joined, ...m } of more.more) {
    const own = mailboxes.find((b) => b.accountId === account && b.name === folder);
    const id = add(account, own?.id ?? (folder as Role), now - days * day, m);
    if (joined) {
      together.push(id);
    }
    if (folder === "drafts") {
      foreign = id;
    }
  }

  if (sharedMail) {
    received = [
      ...received,
      { ...unchosen, id: 2, kind: "account", owner: "anna", name: "Choir office", permission: "write", accountId: 8, color: palette[4], icon: sharedIcon, hasInbox: true },
      { ...unchosen, id: 3, kind: "mailbox", owner: "tom", name: "Bills", account: "Tom at home", permission: "read", accountId: 9, mailboxId: 900, color: palette[2], hasInbox: false },
    ];
    mailboxes.push(...roles.filter((role) => role !== "archive").map((role, i) => ({ id: 800 + i, accountId: 8, name: names[role], delimiter: "/", role, unread: 0, shared: true })));
    mailboxes.push({ id: 900, accountId: 9, name: "Bills", delimiter: "/", role: "", unread: 0, shared: true, onlyRead: true });
    const of = (id: number, mailboxId: number, accountId: number, hours: number, fromName: string, subject: string, snippet: string): Stored =>
      ({ id, mailboxId, accountId, receivedAt: new Date(now - hours * hour).toISOString(), seen: false, flagged: false, hasAttachments: false, snippet, fromName, fromAddr: `${fromName.toLowerCase().replace(/ /g, ".")}@example.org`, subject });
    messages.push(
      of(8001, 800, 8, 1, "Clara Wells", "Rehearsal on Thursday", "Can we begin half an hour later?"),
      of(8002, 800, 8, 30, "Parish hall", "The hall is free", "You can have the large hall on Sunday."),
      of(9001, 900, 9, 2, "Water company", "Bill for December", "Your bill is attached."),
    );
  }
  if (sharedCalendars) {
    received = [
      { ...unchosen, id: 11, kind: "calendar", owner: "anna", name: "Choir", permission: "write", collectionId: 81, color: palette[4], hasInbox: false },
      { ...unchosen, id: 12, kind: "calendar", owner: "tom", name: "Practice", permission: "read", collectionId: 82, color: palette[5], hasInbox: false },
      { ...unchosen, id: 13, kind: "addressbook", owner: "anna", name: "Singers", permission: "write", collectionId: 91, color: "", hasInbox: false },
    ];
  }
  if (withTasks === "shared") {
    received = [...received, { ...unchosen, id: 14, kind: "calendar", owner: "tom", name: more.sharedTaskList, permission: "read", collectionId: 83, color: palette[5], hasInbox: false }];
  }
  /** What others share of one kind, as it is among one's own. */
  const ofOthers = (kind: "calendar" | "addressbook") =>
    received
      .filter((r) => r.kind === kind && r.collectionId)
      .map((r) => ({
        id: r.collectionId!, accountId: null, name: r.name, color: r.color, readOnly: r.permission === "read", serverReadOnly: r.permission === "read", hidden: r.hidden, unreadable: 0, invitations: false, contacts: 0,
        owner: { name: r.owner, shareId: r.id, ...(r.state === "stopped" && { stopped: true }) },
      }));
  /** Calendars that hold nothing but tasks are no calendars for the pages. */
  const isTaskList = (c: { id: number }) => c.id === 83;
  /** Whether others share a folder with Robin, and he does not hide it. */
  const visible = (b: Mailbox) => !b.shared || received.some((r) => !r.hidden && r.accountId === b.accountId && (!r.mailboxId || r.mailboxId === b.id));
  const sharedInboxes = () => mailboxes.filter((b) => b.shared && b.role === "inbox" && visible(b) && received.some((r) => r.inInbox && r.accountId === b.accountId));

  const settings: Preferences = {
    markSeenOnOpen: true, language, contactOrder: "last", notifyDetail: "sender", formatting, conversations, reminders: true, unreadBadge: true, undoSeconds: 10, theme, colorMode: dark ? "dark" : "light", tasksInCalendar: true,
    syncFoldersMinutes: 5, syncDavMinutes: 2, syncFeedsMinutes: 0, ...pace,
  };
  const drafts: (Draft & { /** Someone has written something. Otherwise no list has it. */ edited?: boolean; replaces?: number })[] = [];
  /** Drafts whose message is in the outbox, by its number there. */
  const queued = new Map<number, Draft>();
  /** Drafts that another program has changed, with the id of the newer version. */
  const superseded = new Map<number, number>();
  /** The server cannot be reached. */
  let down = false;
  /** Requests that begin like this wait. */
  const pictures = new Map<number, { type: string; data: Uint8Array }>();
  let slow: { what: string; until: Promise<void> } | undefined;
  let outbox: OutboxItem[] = [];
  let refreshes = 0;
  const streams = new Set<Response>();
  /** How many events there were, as the server counts them. */
  let happened = 0;
  /** Requests that the test wants to know about, such as "POST /api/v1/accounts/refresh". */
  const asked: string[] = [];
  /** Addresses and headers of all requests. */
  const addresses: string[] = [];

  for (let n = 1; n <= manyMessages; n++) {
    add(1, "inbox", now - 6 * day - n * hour, { fromName: `Sender ${n % 40}`, subject: `Number ${n}`, snippet: "One of many.", seen: n % 3 > 0 });
  }
  const enabled = (m: { accountId: number }) => accounts.some((a) => a.id === m.accountId && a.enabled);
  const searched = (m: Message) => enabled(m) || mailboxes.some((b) => b.id === m.mailboxId && b.shared && visible(b));
  const roleOf = (mailboxId: number) => mailboxes.find((b) => b.id === mailboxId)!.role;
  const inView = (view: View, account: number) => (m: Message) =>
    (account ? m.accountId === account : enabled(m) || (view === "inbox" && sharedInboxes().some((b) => b.id === m.mailboxId))) && (view === "starred" ? m.flagged && !["junk", "trash"].includes(roleOf(m.mailboxId)) : roleOf(m.mailboxId) === view);
  const newest = (list: Stored[]) => [...list].sort((a, b) => b.receivedAt.localeCompare(a.receivedAt) || b.id - a.id);
  const conversationOf = (id: number) => (together.includes(id) ? messages.filter((m) => together.includes(m.id)) : messages.filter((m) => m.id === id));

  function page(list: Stored[], query: URLSearchParams | { before?: string; until?: string; limit?: number }, grouped: boolean, members: boolean): MessagePage {
    const { before, until, limit: most, places }: { before?: string; until?: string; limit?: string | number; places?: string } = query instanceof URLSearchParams ? Object.fromEntries(query) : query;
    const limit = Number(most) || 50;
    const every = Number(places);
    const sorted = newest(list).filter((m, i, all) => !grouped || !members || !together.includes(m.id) || i === all.findIndex((x) => together.includes(x.id) && x.mailboxId === m.mailboxId));
    // A cursor is a place, also once its message is gone.
    const cursorOf = (m: Stored) => `${m.receivedAt}|${String(m.id).padStart(9, "0")}`;
    const place = (cursor: string) => sorted.filter((m) => cursorOf(m) >= cursor).length;
    const start = before ? place(before) : 0;
    const end = until ? place(until) : sorted.length;
    const part = sorted.slice(start, Math.min(end, start + limit));
    return {
      messages: part.map((m) => {
        const all = conversationOf(m.id);
        return grouped
          ? {
              ...m,
              conversation: {
                id: together.includes(m.id) ? 1 : -m.id, count: all.length, people: all.length > 1 ? [{ name: all[0].fromName, me: false }, { name: more.me, me: true }] : [{ name: m.fromName, me: false }],
                members: members ? newest(all).filter((x) => x.mailboxId === m.mailboxId).map(({ id, seen, flagged, keywords }) => ({ id, seen, flagged, keywords })) : [],
              },
            }
          : m;
      }),
      nextCursor: start + limit < end ? cursorOf(part.at(-1)!) : "",
      ...(every && { places: { total: sorted.length, every, marks: sorted.filter((_, i) => (i + 1) % every === 0 && i + 1 < sorted.length).map((m) => ({ before: cursorOf(m), at: m.receivedAt })) } }),
    };
  }

  function counted(): Mailbox[] {
    return mailboxes.filter(visible).map((b) => ({ ...b, unread: messages.filter((m) => m.mailboxId === b.id && !m.seen).length }));
  }

  function summaries(): ViewSummary[] {
    return views.flatMap((view) => {
      const parts = withMail(accounts)
        .filter((a) => a.enabled && mailboxes.some((b) => b.accountId === a.id && (view === "starred" || b.role === view)))
        .map((a) => ({ accountId: a.id, unread: messages.filter(inView(view, a.id)).filter((m) => !m.seen).length }));
      const others = view === "inbox" ? sharedInboxes().map((b) => ({ mailboxId: b.id, unread: messages.filter((m) => m.mailboxId === b.id && !m.seen).length })) : [];
      const all = [...parts, ...others];
      return all.length > 0 ? [{ view, unread: all.reduce((sum, p) => sum + p.unread, 0), accounts: parts, ...(others.length > 0 && { shared: others }) }] : [];
    });
  }

  function search({ query, view, accountId = 0, mailboxId, keep = [], ...rest }: SearchRequest): MessagePage {
    const words = query.toLowerCase().match(/tag:"[^"]*"|\S+/g) ?? [];
    const tagged = (m: Stored, name: string) => tags.some((x) => x.name.toLowerCase().startsWith(name) && m.keywords!.includes(x.keyword));
    const fits = (m: Stored) =>
      keep.includes(m.id) ||
      words.every((w) => (w.startsWith("tag:") ? tagged(m, w.slice(4).replaceAll('"', "")) : w === "is:unread" ? !m.seen : w === "is:flagged" ? m.flagged : w === "has:attachment" ? m.hasAttachments : `${m.subject} ${m.fromName} ${m.fromAddr} ${(m.to ?? []).join(" ")} ${m.snippet}`.toLowerCase().includes(w)));
    const where = view ? inView(view, accountId) : mailboxId ? (m: Stored) => m.mailboxId === mailboxId : (m: Stored) => searched(m) && !["junk", "trash"].includes(roleOf(m.mailboxId));
    return page(messages.filter((m) => where(m) && fits(m)), rest, true, false);
  }

  function detail(m: Stored): MessageDetail {
    const first = m.id === 1001;
    const people = (list: [string, string][]) => list.map(([name, addr]) => ({ name, addr }));
    return {
      id: m.id, ref: refOf(m.id), mailboxId: m.mailboxId, accountId: m.accountId, subject: m.subject, from: [{ name: m.fromName, addr: m.fromAddr }],
      to: first ? people(more.to) : [{ name: more.me, addr: accounts.find((a) => a.id === m.accountId)?.mail?.email ?? "choir@example.org" }], cc: first ? people(more.cc) : [], date: m.receivedAt,
      text: first ? sample.body.join("\n\n") : `${m.snippet}\n\n${more.greeting}\n${m.fromName}`, earlierText: "", html: m.id === 1002 ? givenHtml ?? more.html + more.htmlLine.repeat(30) : "",
      remoteImages: remoteImages && m.id === 1002 ? 2 : 0, attachments: first || m.hasAttachments ? [{ id: "2", name: first ? sample.file : `${m.subject.replace(/[^\p{L}\d ]/gu, "")}.pdf`, type: "application/pdf", size: 48_000 }] : [],
      incomplete: false, draft: roleOf(m.mailboxId) === "drafts" && accounts.some((a) => a.id === m.accountId && !a.readOnly), invitation: false, senderCheck: remoteImages ? "noServer" : senderCheck, senderListed: false, origin: { returnPath: "", server: "", spf: "", dkim: "", dmarc: "" },
      ...(lists[m.id] && { listId: lists[m.id] }),
      ...(newsletters[m.id] && roleOf(m.mailboxId) !== "junk" && { unsubscribe: { oneClick: false, host: "", page: "", mail: "", ...newsletters[m.id] } }),
    };
  }

  let lastTag = 0;
  const tags: Tag[] = givenTags.map((x) => ({ ...x, id: ++lastTag }));
  for (const m of messages) {
    m.keywords = keywords[m.id] ?? [];
  }
  const counts = (m: Stored) => enabled(m) && !["junk", "trash"].includes(roleOf(m.mailboxId));
  const unwanted = new Set<string>();
  const listTags = (): TagList => ({
    tags: tags.map((x) => ({ ...x, unread: messages.filter((m) => counts(m) && !m.seen && m.keywords!.includes(x.keyword)).length })),
    found: [...new Set(messages.flatMap((m) => m.keywords!))].filter((k) => !unwanted.has(k) && !tags.some((x) => x.keyword === k)).sort(),
  });

  function act({ ids, action, mailboxId, tagId }: ActionRequest): ActionResults {
    const changed = new Set<number>();
    const results = ids.map((id) => {
      const m = messages.find((x) => x.id === id);
      if (!m) {
        return { id, ok: false };
      }
      const from = m.mailboxId;
      changed.add(from);
      switch (action) {
        case "seen": case "unseen": m.seen = action === "seen"; return { id, ok: true };
        case "tag": case "untag": {
          const { keyword } = tags.find((x) => x.id === tagId)!;
          if (action === "tag" && noKeywords.includes(m.accountId)) {
            return { id, ok: false, error: text("noKeywords", "This mail server does not keep tags in this folder.") };
          }
          m.keywords = [...m.keywords!.filter((k) => k !== keyword), ...(action === "tag" ? [keyword] : [])];
          return { id, ok: true };
        }
        case "flag": case "unflag": m.flagged = action === "flag"; return { id, ok: true };
        case "delete": messages.splice(messages.indexOf(m), 1); return { id, ok: true };
        default: {
          const to = action === "move" ? mailboxId : mailboxes.find((b) => b.accountId === m.accountId && b.role === (action === "notJunk" ? "inbox" : action))?.id;
          if (!to) {
            return { id, ok: false, code: "noArchive" as const };
          }
          m.mailboxId = to;
          changed.add(to);
          return { id, ok: true, movedFrom: from };
        }
      }
    });
    changed.forEach((id) => publish("mailbox.changed", { accountId: 1, mailboxId: id }));
    return { results };
  }

  /** A folder and those inside. */
  const treeOf = (folder: Mailbox) => mailboxes.filter((b) => b.accountId === folder.accountId && (b === folder || b.name.startsWith(`${folder.name}/`)));
  const inside = (folders: Mailbox[]) => messages.filter((m) => folders.some((b) => b.id === m.mailboxId));

  /** What changes folders. Undefined if there is none with the id. */
  function manageFolder(what: string, folder: Mailbox | undefined, query: URLSearchParams, body: unknown): unknown {
    if (!folder) {
      return undefined;
    }
    const tree = treeOf(folder);
    const place = (accountId: number, { name, parentId }: FolderPlace) => {
      const parent = parentId === undefined ? folder.name.split("/").slice(0, -1).join("/") : mailboxes.find((b) => b.id === parentId)?.name;
      const full = [parent, name.trim()].filter(Boolean).join("/");
      return mailboxes.some((b) => b.accountId === accountId && b.name === full && b !== folder) || name.includes("/") ? undefined : full;
    };
    switch (what) {
      case "rename": {
        const name = place(folder.accountId, body as FolderPlace);
        if (!name) {
          return refused(400, { error: text("folderExists", "There is already a folder with this name.") });
        }
        const before = folder.name;
        tree.forEach((b) => (b.name = name + b.name.slice(before.length)));
        break;
      }
      case "contents":
        return {
          messages: inside(tree).length, inside: tree.filter((b) => b !== folder).map((b) => b.name.slice(folder.name.length + 1)), keepsMessages: google.includes(folder.accountId), uidValidity: 1, uidNext: last + 1,
          sharedWith: tree.flatMap((b) => shares.get(`mailbox/${b.id}`) ?? []).map((s) => s.name),
        } satisfies FolderContents;
      case "delete": {
        const full = inside(tree);
        if (full.length > 0 && query.get("withMessages") !== "1") {
          return refused(409, { error: text("folderNotEmpty", "There are messages in this folder by now, so it stays.") });
        }
        const part = full.slice(0, partSize);
        part.forEach((m) => (m.mailboxId = box(folder.accountId, "trash")));
        if (part.length === full.length) {
          tree.forEach((b) => mailboxes.splice(mailboxes.indexOf(b), 1));
        }
        publish("mailbox.changed", { accountId: folder.accountId, mailboxId: 0 });
        return { left: full.length - part.length } satisfies FolderProgress;
      }
      case "empty": {
        const { uidNext, allowExpunge } = body as FolderToEmpty;
        const old = inside([folder]).filter((m) => m.id < uidNext);
        if (othersDeleted && !allowExpunge && old.length > 0) {
          return refused(409, { error: [{ code: "othersDeleted", text: "The server can only remove all messages marked as deleted at once, and this folder has 2 more of them.", values: { count: "2" } }] });
        }
        old.slice(0, partSize).forEach((m) => messages.splice(messages.indexOf(m), 1));
        return { left: Math.max(0, old.length - partSize) } satisfies FolderProgress;
      }
      case "mark": {
        const uidNext = (body as FolderLimit).uidNext || Math.max(...messages.map((m) => m.id)) + 1;
        const unread = inside([folder]).filter((m) => !m.seen && m.id < uidNext);
        const part = unread.slice(0, partSize);
        part.forEach((m) => (m.seen = true));
        publish("mailbox.changed", { accountId: folder.accountId, mailboxId: folder.id });
        return { uidValidity: 1, uidNext, uids: part.map((m) => m.id), left: unread.length - part.length } satisfies FolderMarked;
      }
      case "unmark":
        inside([folder]).filter((m) => (body as FolderUnmark).uids.includes(m.id)).forEach((m) => (m.seen = false));
        publish("mailbox.changed", { accountId: folder.accountId, mailboxId: folder.id });
        return null;
    }
    publish("mailbox.changed", { accountId: folder.accountId, mailboxId: folder.id });
    return (rulesStay ? { warning: text("rulesNotFollowed", "The folder has its new name, but the rules that use it could not be changed. Until you change them, they leave mail where it is.") } : {}) satisfies RenamedFolder;
  }

  function publish(event: string, data: unknown) {
    happened++;
    streams.forEach((s) => s.write(`event: ${event}\nid: made-${happened}\ndata: ${JSON.stringify(data)}\n\n`));
  }

  const status = (id: number): AccountStatus => ({
    accountId: id, state: stopped.includes(id) ? "stopped" : accounts.find((a) => a.id === id)?.enabled ? "idle" : "paused", lastSuccess: new Date(now).toISOString(),
    ...(stopped.includes(id) && { lastError: [{ code: "loginRefused", text: "The server refused the login." }] as AccountStatus["lastError"] }),
  });

  /** The latest messages from a contact and to them, as the server finds them. */
  function messagesWith(c: ContactDetails): ContactMessage[] {
    const wanted = c.emails.map((e) => e.value.toLowerCase());
    const people = (m: Stored) => [m.fromAddr, ...(m.to ?? [])].map((a) => a.toLowerCase());
    return newest(messages.filter((m) => enabled(m) && !["junk", "trash", "drafts"].includes(roleOf(m.mailboxId)) && people(m).some((a) => wanted.includes(a))))
      .slice(0, 5)
      .map(({ id, mailboxId, accountId, subject, receivedAt }) => ({ id, mailboxId, accountId, subject, receivedAt, sent: roleOf(mailboxId) === "sent" }));
  }
  const envelopes = fakeKeys({ keys, otherKeys, protections, offers, secretKey, unconfirmed: () => confirmFirst, changed: () => publish("keys.changed", {}) });
  const people = fakeUsers({ users: others, admins, out, setupCode, publicUrl, tooManyAttempts, backups, twoSteps, secretKey, unconfirmed: () => confirmFirst, ended: () => publish("session.ended", {}) });
  const davStatuses = (): DAVAccountStatus[] =>
    accounts.filter((a) => a.dav).map((a) => {
      const refusing = a.id === (ownServer === "stopped" ? 91 : calendarStopped ? accountOf(0) : 0);
      return { accountId: a.id, state: refusing ? "stopped" : a.enabled ? "idle" : "paused", lastSuccess: new Date(now).toISOString(), ...(refusing && { lastError: text("loginRefused", "The server refused the login.") }) };
    });
  const taskLists: Calendar[] = (withTasks ? more.taskLists : []).map((name, i) => ({ id: 71 + i, accountId: accountOf(allInOne ? i : 0), name: long && i === 0 ? `${name} ${word}` : name, color: palette[i + 1], readOnly: false, serverReadOnly: false, hidden: false, unreadable: 0, invitations: false }));
  const { contacts, addressBooks, entries, conflict, ...addressBook } = fakeContacts({
    long, photos, many: manyContacts, readOnlyBooks, login, accountOf, statuses: davStatuses, received: () => ofOthers("addressbook"), messagesWith, changed: () => publish("contacts.changed", {}),
  });
  if (sharedCalendars) {
    contacts.push({ ...contacts[0], id: 901, addressBookId: 91, firstName: "Clara", lastName: "Wells", name: "Clara Wells", organization: "", hasPhoto: false, emails: entries([["home", "clara.wells@example.org"]]), phones: [] });
  }
  const { calendars, events, ...calendar } = fakeCalendar({
    long, some, hidden: hiddenCalendars, onlyToRead: onlyCalendarsToRead, birthdays, subscribed, login, accountOf, statuses: davStatuses, shared: sharedCalendars, received: () => ofOthers("calendar").filter((c) => !isTaskList(c)),
    taskLists, address: accounts[0]?.mail?.email ?? "", contacts, changed: () => publish("calendar.changed", {}),
  });
  const rules = fakeRules(sieve, { accounts, mailboxes, refused, changed: () => publish("rules.changed", {}) });
  const contactGroups = fakeGroups({ contacts, given: givenGroups, changed: () => publish("contacts.changed", {}) });
  const lookSame = fakeDuplicates({ contacts, groups: contactGroups.groups, given: givenDuplicates, dropped: merging.dropped ?? [], warning: merging.warning, changed: () => publish("contacts.changed", {}), conflict });
  const later = fakeLater({
    messages, mailboxes, refused, conversation: (id) => (together.includes(id) ? 1 : -id),
    changed: (ids) => {
      ids.forEach((mailboxId) => publish("mailbox.changed", { accountId: 1, mailboxId }));
      publish("later.changed", {});
    },
  });
  if (withLater) {
    const [photos, planning, , minutes] = messages.filter((m) => m.id > 1128);
    const at = (days: number, clock: number) => new Date(startOfDay("2026-12-24", "Europe/Berlin") + days * day + clock * hour).toISOString();
    later.putAway({ ids: [1006], at: at(4, 8) });
    later.putAway({ ids: [1002], at: at(1, 8) });
    minutes.mailboxId = later.folderOf(minutes.accountId); // by another program
    later.wait(photos.id, at(-1, 8), true);
    later.wait(planning.id, at(3, 8));
  }
  const toDo = fakeTasks(withTasks ? more.tasks.map((x, i) => (long && i === 1 ? { ...x, title: `${x.title} ${word}`, notes: word } : x)) : [], {
    lists: taskLists, received: () => ofOthers("calendar").filter(isTaskList), many: manyTasks, statuses: davStatuses, color: palette[4], publish, refused, moment, now,
  });
  const passkeys = more.passkeys.map((name, i) => ({ id: i + 1, name, createdAt: new Date(now - 30 * day).toISOString(), lastUsedAt: i === 0 ? new Date(now - day).toISOString() : "", elsewhere: false, copied: copiedPasskey && i === 0 }));
  const silent: number[] = [];
  const logins = [{ id: 2, userAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 19_0 like Mac OS X) Version/19.0 Mobile Safari/604.1", createdAt: new Date(now - 9 * day).toISOString(), lastSeenAt: new Date(now - day).toISOString(), method: "passkey", current: false }] satisfies LoginEntry[];
  let lastId = 100;
  let codeAsked = 0;
  let result: SignInResult | null = signedIn ? { accountId: 1, ...(signedIn === "badly" && { error: text("signInUsed", "This sign-in has ended.") }) } : null;
  const shares = new Map(Object.entries(given));
  /** Of the user who is logged in. */
  const password = "geheim";
  let lastDraft = 0;
  /** Takes a draft away, and tells the other windows. */
  function remove(id: number): Draft | undefined {
    const at = drafts.findIndex((d) => d.id === id);
    const [d] = at < 0 ? [] : drafts.splice(at, 1);
    if (d) {
      lastDraft = Math.max(lastDraft, id);
      publish("drafts.changed", {});
    }
    return d;
  }
  const toRich = (plain: string): RichText => plain.split("\n").map((line) => ({ kind: "text", spans: line ? [{ text: line }] : [] }));
  /** The answer of a route, or undefined if there is none. */
  function answer(method: string, path: string, query: URLSearchParams, body: unknown): unknown {
    const one = /^\/(\w[\w-]*)\/(\d+)(?:\/(\w+))?$/.exec(path);
    const id = Number(one?.[2]);
    const message = one?.[1] === "messages" ? messages.find((m) => m.id === id && mailboxes.some((b) => b.id === m.mailboxId && visible(b))) : undefined;
    const grouped = query.get("grouped") === "1";
    if (failing.includes(`${method} ${path}`)) {
      return refused(500, { error: text("internalError", "Something went wrong on the server.") });
    }
    if (people.loggedOut() && !/^\/(auth|invite|setup)(\/|$)/.test(path)) {
      return refused(401, { error: text("notLoggedIn", "Not logged in.") });
    }
    const aboutLater = later.answer(method, path, body);
    if (aboutLater) {
      return aboutLater.body;
    }
    const aboutKeys = envelopes.answer(method, path, query, body);
    if (aboutKeys !== undefined) {
      return aboutKeys;
    }
    const aboutDuplicates = lookSame.answer(method, path, body);
    if (aboutDuplicates) {
      return aboutDuplicates.body;
    }
    const aboutGroups = contactGroups.answer(method, path, body);
    if (aboutGroups) {
      return aboutGroups.body;
    }
    const aboutRules = rules.answer(method, path, body);
    if (aboutRules) {
      return aboutRules.body;
    }
    const aboutTasks = toDo.answer(method, path, query, body);
    if (aboutTasks) {
      return aboutTasks.body;
    }
    if (method === "GET" && path === "/messages/find") {
      return placeOf(query.get("ref")!, messages);
    }
    for (const part of [people, addressBook, calendar]) {
      const about = part.answer(method, path, query, body);
      if (about !== undefined) {
        return about;
      }
    }
    // The kind in it is no number.
    const [, kind, target, whom] = /^\/shares\/(?!ended)(\w+)\/(\d+)(?:\/(\d+))?$/.exec(path) ?? [];
    if (kind) {
      const key = `${kind}/${target}`;
      const list = shares.get(key) ?? [];
      const onlyRead = kind === "account" ? readOnly.includes(Number(target)) : kind === "addressbook" && readOnlyBooks.includes(Number(target));
      if (method === "GET") {
        return { shares: list, onlyRead, log: shareLog } satisfies Sharing;
      }
      const rest = list.filter((s) => s.id !== Number(whom));
      const { permission } = (body ?? {}) as ShareChange;
      if (onlyRead && permission === "write") {
        return refused(403, { error: text("onlySharedToRead", "Scrinium only reads this itself, so others can only get it to read.") });
      }
      const u = people.people.find((p) => p.id === Number(whom))!;
      shares.set(key, [...rest, ...(method === "PUT" ? [{ id: u.id, name: u.name, permission, locked: u.locked }] : [])].sort((a, b) => a.name.localeCompare(b.name)));
      return null;
    }
    switch (`${method} ${path.replace(/\/\d+(?=\/|$)/g, "/#")}`) {

      case "GET /preferences": return settings;
      case "GET /users": return people.people.filter((u) => u.id !== people.whoAmI().id && !u.locked).map(({ id, name }): OtherUser => ({ id, name }));
      case "GET /shares/ended": return endedShares;
      case "DELETE /shares/ended/#": endedShares = endedShares.filter((s) => s.id !== Number(path.split("/").at(-1))); publish("shares.changed", {}); return null;
      case "GET /shared": return received;
      case "PATCH /shared/#": Object.assign(received.find((r) => r.id === id)!, body); publish("shares.changed", {}); return null;
      case "PATCH /preferences": return Object.assign(settings, body);
      case "GET /status": return { version, schemaVersion, accounts: accounts.length, hasSecretKey: secretKey, calendarServer: builtinServer === "none" ? "" : builtin, maxUploadBytes: 25_000_000, minSyncMinutes } satisfies Status;
      case "GET /accounts": return accounts;
      case "POST /accounts": {
        const { password: _, davPassword: _own, newPicture, ...fields } = body as NewAccount;
        if (fields.dav && elsewhere(fields.dav)) {
          return refused(409, { error: keptElsewhere });
        }
        const a: Account = { ...fields, name: fields.name || fields.mail?.email || "Scrinium", id: ++lastId, ...asForAll, mail: null, dav: null };
        accounts.push(Object.assign(a, partsOf(fields, a), pictured(a.id, newPicture)));
        return a;
      }
      case "PATCH /accounts/#": {
        const { password: _, davPassword: _own, newPicture, ...fields } = body as Partial<AccountChange>;
        const a = accounts.find((a) => a.id === id);
        return a && Object.assign(a, fields, partsOf(fields, a), pictured(id, newPicture));
      }
      case "PUT /accounts/order": {
        const { ids } = body as AccountOrder;
        const place = (a: Account) => (ids.includes(a.id) ? ids.indexOf(a.id) : ids.length);
        accounts.sort((a, b) => place(a) - place(b));
        return null;
      }
      case "PUT /accounts/#/pace": Object.assign(accounts.find((a) => a.id === Number(path.split("/")[2]))!, body); return null;
      case "DELETE /accounts/#": accounts.splice(accounts.findIndex((a) => a.id === id), 1); return null;
      case "POST /accounts/test": {
        const { mail, dav, password } = body as NewAccount;
        const login = password === "wrong" ? { ok: false, error: text("loginRefused", "The server refused the login.") } : { ok: true };
        return {
          imap: mail && login, smtp: mail && login,
          dav: dav && (elsewhere(dav) ? { ok: false, error: keptElsewhere } : { ok: true }),
        } satisfies AccountTestResult;
      }
      case "POST /accounts/calendar-server": {
        const { of } = body as CalendarServerOf;
        if (!of.endsWith("example.org")) {
          return refused(404, { error: [{ code: "calendarNotFound", values: { domain: of }, text: `Scrinium has found no server for calendars and contacts at ${of}. Enter its address.` }] });
        }
        return { address: "https://calendars.example.org/", contactsAddress: "https://contacts.example.org/" } satisfies FoundCalendarServer;
      }
      case "POST /accounts/mail-server": {
        const { of } = body as MailServerOf;
        const known: Record<string, FoundMailServer> = {
          "company.example": { exchangers: ["aspmx.l.google.com"] }, "firm.example": { exchangers: ["firm-example.mail.protection.outlook.com"] },
          "own.example": { exchangers: ["mx.own.example"], imap: { host: "mail.own.example", port: 993, security: "tls" }, smtp: { host: "mail.own.example", port: 587, security: "starttls" } },
        };
        return known[of] ?? ({ exchangers: [] } satisfies FoundMailServer);
      }
      case "GET /accounts/#/auth-server": return { server: "mx.example.org", messages: 20, named: 18 } satisfies AuthServer;
      case "PUT /accounts/#/auth-server": accounts.find((a) => a.id === Number(path.split("/")[2]))!.mail!.authServer = (body as { server: string }).server; return null;
      case "POST /accounts/#/senders": {
        const s: Sender = { ...(body as NewSender), id: ++lastId, main: false, default: false, needsName: false };
        accounts.find((a) => a.id === id)!.mail!.senders.push(s);
        return s;
      }
      case "PATCH /accounts/#/senders/#": {
        const { senders } = accounts.find((a) => a.id === Number(path.split("/")[2]))!.mail!;
        const s = senders.find((s) => s.id === Number(path.split("/").at(-1)))!;
        const change = body as SenderChange;
        if (change.default) {
          senders.forEach((other) => (other.default = false));
        }
        return Object.assign(s, change, change.name !== undefined && { needsName: false });
      }
      case "DELETE /accounts/#/senders/#": {
        const { senders } = accounts.find((a) => a.id === Number(path.split("/")[2]))!.mail!;
        senders.splice(senders.findIndex((s) => s.id === Number(path.split("/").at(-1))), 1);
        return null;
      }
      case "GET /accounts/#/status": return status(id);
      case "POST /accounts/refresh":
        refreshes++;
        accounts.filter((a) => a.enabled).forEach((a) => publish("account.status", { ...status(a.id), state: "syncing" }));
        return null;
      case "GET /mailboxes": return counted();
      case "POST /accounts/#/mailboxes": {
        const { name, parentId } = body as FolderPlace;
        const full = [mailboxes.find((b) => b.id === parentId)?.name, name.trim()].filter(Boolean).join("/");
        if (mailboxes.some((b) => b.accountId === id && b.name === full)) {
          return refused(400, { error: text("folderExists", "There is already a folder with this name.") });
        }
        mailboxes.push({ id: ++lastId + 5000, accountId: id, name: full, delimiter: "/", role: "", unread: 0 });
        return { id: lastId + 5000, role: "" } satisfies CreatedFolder;
      }
      case "PATCH /mailboxes/#": return manageFolder("rename", mailboxes.find((b) => b.id === id), query, body);
      case "DELETE /mailboxes/#": return manageFolder("delete", mailboxes.find((b) => b.id === id), query, body);
      case "GET /mailboxes/#/contents": return manageFolder("contents", mailboxes.find((b) => b.id === id), query, body);
      case "POST /mailboxes/#/empty": return manageFolder("empty", mailboxes.find((b) => b.id === id), query, body);
      case "POST /mailboxes/#/seen": return manageFolder("mark", mailboxes.find((b) => b.id === id), query, body);
      case "POST /mailboxes/#/unseen": return manageFolder("unmark", mailboxes.find((b) => b.id === id), query, body);
      case "GET /views": return summaries();
      case "GET /messages": return !counted().some((b) => b.id === Number(query.get("mailbox"))) ? undefined : page(messages.filter((m) => m.mailboxId === Number(query.get("mailbox"))), query, grouped, true);
      case "POST /messages/#/unsubscribe": {
        const { way } = body as UnsubscribeRequest;
        if (way === "oneClick" && listRefuses) {
          return refused(502, { error: [{ code: "endRefused", text: "news.example.org has refused it (error 404).", values: { host: "news.example.org", status: "404" } }] });
        }
        if (way === "mail") {
          drafts.push({ id: ++lastDraft, accountId: 1, senderId: 10, to: newsletters[id].mail ?? "", cc: "", bcc: "", rich: null, subject: "unsubscribe", text: "", attachments: [], images: [], updatedAt: new Date(now).toISOString(), notice: "", encrypt: false, sign: false, quotesSecret: false });
          return { draftId: lastDraft } satisfies UnsubscribeAnswer;
        }
        newsletters[id].done = { way, at: new Date(now).toISOString() };
        return {} satisfies UnsubscribeAnswer;
      }
      case "POST /messages/actions": return act(body as ActionRequest);
      case "GET /messages/#": return message && envelopes.protect(detail(message));
      case "GET /messages/#/conversation": return message && conversationOf(id).map((m): ConversationMessage => ({ ...m, me: roleOf(m.mailboxId) === "sent" }));
      case "POST /messages/#/opened":
        if (message && !message.seen) {
          message.seen = true;
          publish("mailbox.changed", { accountId: message.accountId, mailboxId: message.mailboxId });
        }
        return null;
      case "POST /search": return search(body as SearchRequest);

      case "POST /search/calendar": return { events: [], more: false, skipped: false } satisfies FoundEvents;
      case "GET /tags": return listTags();
      case "POST /tags": {
        const { name, color, keyword } = body as NewTag;
        if (tags.some((x) => x.name.toLowerCase() === name.toLowerCase())) {
          return refused(400, { error: [{ code: "tagExists", text: `There is already a tag “${name}”.`, values: { name } }] });
        }
        const tag = { id: ++lastTag, name: name.trim(), color, keyword: keyword ?? name.trim().toLowerCase().replaceAll(" ", "_") };
        tags.push(tag);
        return tag;
      }
      case "PUT /tags/order": {
        const { ids } = body as TagOrder;
        tags.sort((a, b) => ids.indexOf(a.id) - ids.indexOf(b.id));
        return null;
      }
      case "PUT /tags/#": Object.assign(tags.find((x) => x.id === id)!, body); return null;
      case "DELETE /tags/#": {
        const [tag] = tags.splice(tags.findIndex((x) => x.id === id), 1);
        if (query.get("messages")) {
          messages.forEach((m) => (m.keywords = m.keywords!.filter((k) => k !== tag.keyword)));
        }
        unwanted.add(tag.keyword);
        return { left: 0 };
      }
      case "GET /tags/#/messages": {
        const keyword = tags.find((x) => x.id === Number(path.split("/")[2]))?.keyword;
        return keyword && page(messages.filter((m) => counts(m) && m.keywords!.includes(keyword)), query, grouped, false);
      }
      case "GET /templates": return templates;
      case "POST /templates": {
        const { fromMessage: _, ...content } = body as NewTemplate;
        templates.push({ ...content, id: ++lastId });
        return templates.at(-1);
      }
      case "PUT /templates/#": Object.assign(templates.find((x) => x.id === id)!, body); return null;
      case "DELETE /templates/#": templates.splice(templates.findIndex((x) => x.id === id), 1); return null;
      case "GET /drafts": return [
        ...drafts.filter((d) => d.edited && !superseded.has(d.id)).map(({ id, accountId, to, subject, updatedAt, notice, replaces }) => ({ id, accountId, to, subject, updatedAt, notice, ...(replaces && { replaces }) })),
        ...messages.filter((m) => m.id === foreign && !accounts[0].readOnly).map((m) => ({ id: 0, accountId: 1, to: more.waiting.to, subject: m.subject, updatedAt: m.receivedAt, messageId: m.id, notice: "" as const })),
      ] satisfies DraftSummary[];
      case "POST /drafts": {
        const from = body as { mode: string; accountId?: number; senderId?: number; messageId?: number };
        const answered = messages.find((m) => m.id === from.messageId);
        if (answered && envelopes.closed(answered.id)) {
          return envelopes.unlockFirst();
        }
        const accountId = from.accountId ?? accounts.find((a) => a.id === answered?.accountId)?.id ?? 1; // nobody writes for others
        const d: Draft = {
          id: ++lastDraft, accountId, senderId: from.senderId ?? accountId * 10, to: answered && from.mode !== "forward" ? `${answered.fromName} <${answered.fromAddr}>` : "", cc: "", bcc: "", rich: null,
          subject: answered ? `${from.mode === "forward" ? "Fwd" : "Re"}: ${answered.subject}` : "", text: answered ? more.quoted : "", attachments: [], images: [], updatedAt: new Date(now).toISOString(), notice: "",
          encrypt: envelopes.secret(from.messageId), sign: envelopes.secret(from.messageId), quotesSecret: envelopes.secret(from.messageId),
        };
        if (settings.formatting) {
          d.rich = toRich(d.text);
        }
        drafts.push(d);
        return d;
      }
      case "GET /drafts/#": return drafts.find((d) => d.id === (superseded.get(id) ?? id));
      case "PUT /drafts/#": {
        const d = drafts.find((d) => d.id === id);
        if (!d) {
          return undefined;
        }
        if ((body as DraftContent).subject.length > 1000) {
          return refused(400, { error: text("tooLong", "The message is too long.") });
        }
        superseded.delete(id); // then there are two
        Object.assign(d, body, { edited: true, updatedAt: new Date(now).toISOString() });
        return null;
      }
      case "POST /drafts/#/closed": return drafts.some((d) => d.id === id) ? null : undefined;
      case "DELETE /drafts/#": return remove(id) ? null : undefined;
      case "POST /drafts/convert": {
        const { text: plain, rich } = body as { text?: string; rich?: RichText };
        return plain !== undefined
          ? { text: plain, rich: toRich(plain), plain: true }
          : { text: rich!.map((b) => b.spans.map((s) => s.text).join("")).join("\n"), rich, plain: rich!.every((b) => b.kind === "text" && b.spans.every((s) => Object.keys(s).length === 1)) };
      }
      case "DELETE /uploads/#": drafts.forEach((d) => (d.attachments = d.attachments.filter((f) => f.id !== id))); return null;
      case "POST /messages/send": {
        const { draftId, at } = body as SendRequest;
        const d = remove(draftId);
        if (!d) {
          return undefined;
        }
        if (envelopes.mustUnlock(d)) {
          drafts.push(d);
          return envelopes.unlockFirst();
        }
        if (!d.to.includes("@")) {
          drafts.push(d);
          return refused(400, { error: text("noRecipient", "Enter at least one recipient.") });
        }
        const outboxId = ++lastId;
        queued.set(outboxId, d);
        if (at) {
          outbox.push({ id: outboxId, accountId: d.accountId, to: d.to, subject: d.subject, state: "queued", nextAttemptAt: at, createdAt: new Date(now).toISOString(), editable: true, scheduledAt: at, senderId: d.senderId });
        }
        publish("outbox.changed", {});
        return { outboxId, undoSeconds: settings.undoSeconds } satisfies SendResponse;
      }
      case "POST /outbox/#/edit": {
        const d = queued.get(id);
        if (!d) {
          return undefined;
        }
        queued.delete(id);
        outbox = outbox.filter((o) => o.id !== id);
        drafts.push(d);
        return { draftId: d.id };
      }
      case "GET /outbox": return outbox;

      case "GET /image-senders": return imageSenders;
      case "DELETE /image-senders": imageSenders = imageSenders.filter((a) => a !== (body as { address: string }).address); return null;
      case "GET /notifications": return { publicKey: secretKey ? "made-up" : "", devices: notified ? [{ id: 1, name: "Chrome", createdAt: new Date(now).toISOString(), current: true }] : [], silent } satisfies NotificationSettings;
      case "PUT /notifications/accounts/#": silent.splice(0, silent.length, ...silent.filter((a) => a !== Number(path.split("/").at(-1))), ...((body as { notify: boolean }).notify ? [] : [Number(path.split("/").at(-1))])); return null;
      case "GET /oauth/providers": return [...(google.length > 0 ? [{ id: "google", name: "Google" }] : []), ...(microsoft ? [{ id: "microsoft", name: "Microsoft" }] : [])];
      case "POST /oauth/microsoft/start": codeAsked = 0; return { code: { code: "ABCD2345E", page: "https://microsoft.example/link", expires: new Date(now + 15 * 60_000).toISOString() } } satisfies SignInResponse;
      case "POST /oauth/code": // entered before the third question
        return (++codeAsked < 3 ? { waiting: true } : microsoft?.ends === "badly" ? { error: text("signInExpired", "The sign-in has expired.") } : { accountId: 1 }) satisfies SignInResult;
      case "POST /oauth/google/start": return { url: "/settings/accounts?signin" };
      case "GET /oauth/result": {
        const told = result;
        result = null; // only once
        return told ? told : { [asNull]: true };
      }
      case "POST /auth/confirm": {
        const { code } = body as Confirmation;
        if (code !== undefined && !people.useCode(code)) {
          return refused(400, { error: text("wrongCode", "The code is wrong.") });
        }
        confirmFirst = false;
        return null;
      }
      case "POST /password":
        if (tooManyAttempts) {
          return people.wait();
        }
        if ((body as PasswordChange).old !== password) {
          return refused(400, { error: text("wrongPassword", "That is not your password.") });
        }
        logins.length = 0;
        return null;
      case "GET /auth/passkeys": return { passkeys, ...(noPasskeys && { problem: text("passkeyInsecure", "Passkeys need https.") }) } satisfies PasskeySettings;
      case "POST /auth/passkeys/options": return { challenge: "bWFkZXVw", rpId: "localhost", algorithms: [-7], existing: [], userHandle: "bWFkZXVw", userName: people.whoAmI().name } satisfies NewPasskeyRequest;
      case "POST /auth/passkeys": return null;
      case "PATCH /auth/passkeys/#": Object.assign(passkeys.find((p) => p.id === Number(path.split("/").at(-1)))!, body); return null;
      case "DELETE /auth/passkeys/#":
        if (confirmFirst) {
          return refused(403, { error: text("confirmFirst", "Confirm first who you are.") });
        }
        passkeys.splice(passkeys.findIndex((p) => p.id === Number(path.split("/").at(-1))), 1);
        return null;
      case "GET /auth/sessions": return [{ id: 1, userAgent: "Mozilla/5.0 (X11; Linux x86_64) Chrome/140", createdAt: new Date(now - day).toISOString(), lastSeenAt: new Date(now).toISOString(), method: "password", current: true }, ...logins] as LoginEntry[];
      case "DELETE /auth/sessions": logins.length = 0; return null;
      case "GET /import": return { import: null } satisfies CurrentImport;
    }
    const view = /^\/views\/(\w+)$/.exec(path)?.[1] as View | undefined;
    if (method === "GET" && view) {
      return page(messages.filter(inView(view, Number(query.get("account")))), query, grouped, view !== "starred");
    }
    return method === "GET" ? undefined : null;
  }

  return {
    /** To look at, and to change behind the back of the browser. */
    mailboxes,
    asked,
    publish,
    messages,
    events,
    calendars,
    toDo,
    rules,
    accounts,
    /** The names of all preferences. */
    preferences: Object.keys(settings),
    contacts,
    groups: contactGroups.groups,
    addressBooks,
    drafts,
    /** What waits to be sent, by its number. */
    queued,
    templates,
    /** The images in texts, by their uploads. */
    pictures,
    /** Takes a draft away, as another window that sends or discards it. */
    remove,
    /** Another window takes a message back. */
    putBack(d: Draft) {
      drafts.push(d);
      publish("drafts.changed", {});
    },
    /** Another program changes a draft. */
    changeElsewhere(id: number, change: Partial<Draft>) {
      const newer = { ...drafts.find((d) => d.id === id)!, ...change, id: (lastDraft = Math.max(lastDraft, id) + 1), edited: true, notice: "changedElsewhere" as const, replaces: id };
      drafts.push(newer);
      superseded.set(id, newer.id);
      publish("drafts.changed", {});
      return newer.id;
    },
    /** From now on, the server cannot be reached, or it is there again. */
    setDown(is: boolean) {
      down = is;
      if (down) {
        streams.forEach((s) => s.destroy());
      }
    },
    /** Drafts and files, or other requests, are only answered after the function that this returns is called. */
    slowDown(what = ""): () => void {
      let go = () => {};
      slow = { what, until: new Promise((resolve) => (go = resolve)) };
      return () => {
        slow = undefined;
        go();
      };
    },
    /** Someone logs this browser out from elsewhere. */
    endSession({ silently = false } = {}) {
      people.logOut();
      if (!silently) {
        publish("session.ended", {});
      }
    },
    refreshes: () => refreshes,
    /** How many pages are connected for live updates. */
    connected: () => streams.size,
    /** The connections that are there say nothing any more, but new ones do. */
    silence: () => streams.clear(),
    people: people.people,
    shares,
    received: () => received,
    /** Something changes with what others share. */
    share(now: ReceivedShare[]) {
      received = now;
      publish("shares.changed", {});
    },
    /** Makes a link as an administrator does elsewhere, and returns its token. An earlier one is over. */
    invite: (name: string) => people.inviteUser(people.people.find((u) => u.name === name)!.id).link.split("#")[1],
    addresses,
    /** Something that waits to be sent, and needs the user. */
    fillOutbox() {
      outbox = [{ id: 1, accountId: 1, ...more.waiting, state: "failed", nextAttemptAt: "", createdAt: new Date(now - hour).toISOString(), editable: true, scheduledAt: "", senderId: 10 }];
      publish("outbox.changed", {});
    },
    /** For the server of Vite. Returns false if a request is none for the API. */
    handle(req: Request, res: Response): boolean {
      const url = new URL(req.url ?? "/", "http://localhost");
      addresses.push(`${req.url} ${JSON.stringify(req.headers)}`);
      if (url.pathname === "/locales/") {
        res.setHeader("Content-Type", "application/json");
        res.end(JSON.stringify([{ code: "en", name: "English" }, { code: "de", name: "Deutsch" }] satisfies Locale[]));
        return true;
      }
      const language = /^\/locales\/(\w+)\.json$/.exec(url.pathname)?.[1];
      // Without a query, it is no import of a module.
      if (language && !url.search) {
        res.setHeader("Content-Type", "application/json");
        res.end(readFileSync(new URL(`../../locales/${language}.json`, import.meta.url), "utf8"));
        return true;
      }
      if (!url.pathname.startsWith("/api/v1/")) {
        return false;
      }
      const path = url.pathname.slice("/api/v1".length);
      if (down) {
        res.destroy();
        return true;
      }
      res.setHeader("Scrinium-State", `made-${happened}`);
      if (/^\/contacts\/\d+\/photo$/.test(path)) {
        res.writeHead(302, { Location: "/icon-192.png" }).end();
        return true;
      }
      const button = /^\/accounts\/(\d+)\/picture$/.exec(path);
      if (button) {
        const png = accountPictures.get(Number(button[1]));
        res.writeHead(png ? 200 : 404, { "Content-Type": "image/png" }).end((png ? Uint8Array.from(atob(png), (c) => c.charCodeAt(0)) : "") as unknown as string);
        return true;
      }
      if (path === "/events") {
        res.writeHead(200, { "Content-Type": "text/event-stream", "Cache-Control": "no-store" });
        res.write(`event: hello\nid: made-${happened}\ndata: {}\n\n`);
        streams.add(res);
        res.on("close", () => streams.delete(res));
        return true;
      }
      const image = /^\/uploads\/(\d+)$/.exec(path);
      if (image && req.method === "GET") {
        const found = pictures.get(Number(image[1]));
        res.writeHead(found ? 200 : 404, { "Content-Type": found?.type ?? "text/plain" }).end(found?.data as unknown as string); // it takes bytes, too
        return true;
      }
      let text = "";
      const parts: Uint8Array[] = [];
      req.on("data", (part) => parts.push(part as Uint8Array));
      req.on("end", () => {
        const all = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
        parts.reduce((at, p) => (all.set(p, at), at + p.length), 0);
        text = new TextDecoder().decode(all);
        if (path === "/uploads") {
          const draftId = Number(/name="draftId"\r\n\r\n(\d+)/.exec(text)?.[1]);
          const [, name, content] = /filename="([^"]+)"[^]*?\r\n\r\n([^]*)\r\n--/.exec(text) ?? [];
          asked.push(`POST /uploads ${name}`);
          void (slow?.until ?? Promise.resolve()).then(() => {
            const d = drafts.find((d) => d.id === draftId);
            const inText = text.includes('name="image"');
            const upload: Upload = { id: ++lastId, name, type: "text/plain", size: content.length };
            if (d && inText) {
              const type = /Content-Type: (image\/\w+)/.exec(text)?.[1] ?? "";
              const bytes = new TextDecoder("latin1").decode(all); // one character for each
              const start = bytes.indexOf("\r\n\r\n", bytes.indexOf('name="image"')) + 4;
              const data = all.subarray(start, bytes.lastIndexOf("\r\n--"));
              Object.assign(upload, { name: `image.${type === "image/jpeg" ? "jpg" : type.slice(6)}`, type, size: data.length });
              pictures.set(upload.id, { type, data });
              d.images = [...d.images, upload];
            } else if (d) {
              d.attachments = [...d.attachments, upload];
            }
            if (d) {
              d.edited = true;
            }
            res.writeHead(d ? 201 : 404, { "Content-Type": "application/json" }).end(JSON.stringify(d ? upload : { error: [{ code: "notFound", text: "no such draft" }] }));
          });
          return;
        }
        asked.push(`${req.method} ${path}${text ? ` ${text}` : ""}`);
        if (slow && `${req.method} ${path}`.startsWith(slow.what || "PUT /drafts/")) {
          void slow.until.then(finish);
        } else {
          finish();
        }
      });
      const finish = () => {
        const result = answer(req.method ?? "GET", path, url.searchParams, text ? (JSON.parse(text) as unknown) : undefined);
        if (result === undefined) {
          res.writeHead(404, { "Content-Type": "application/json" });
          res.end(JSON.stringify({ error: [{ code: "notFound", text: `no ${req.method} ${path}` }] }));
        } else if (result instanceof Refused) {
          res.writeHead(result.status, { "Content-Type": "application/json" });
          res.end(JSON.stringify(result.body));
        } else if (typeof result === "object" && result !== null && asNull in result) {
          res.writeHead(200, { "Content-Type": "application/json" });
          res.end("null");
        } else if (result === null) {
          res.writeHead(204).end();
        } else {
          res.writeHead(200, { "Content-Type": "application/json" });
          res.end(JSON.stringify(result));
        }
      };
      return true;
    },
  };
}
