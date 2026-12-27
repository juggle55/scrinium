// An API with made-up data, for tests and pictures of the pages in a real browser. It
// remembers what is done with messages, and knows only as much as the pages ask for.

import { readFileSync } from "node:fs";
import type { NewTemplate, Template, Newsletter, UnsubscribeAnswer, UnsubscribeRequest, CreatedFolder, FolderContents, FolderPlace, FolderLimit, FolderMarked, FolderProgress, FolderToEmpty, FolderUnmark, FirstUser,
  Account, AccountChange, AccountStatus, AccountTestResult, ActionRequest, ActionResults, AddressBooks, AnsweredInvitation, AuthServer, BackupState, ChosenPassword, Calendar, CalendarEventDetails, CalendarPeriod, Calendars, Contact, ContactChange, ContactDetails, ContactEntry, ContactGroup, ContactKind, ContactMessage, ContactRefusal, ContactRemoval, ConversationMessage, CreatedUser, CurrentImport, DAVStatus, DAVAccount, DAVLogin, DeletedUser, Draft, DraftContent,
  DraftSummary, DuplicateContacts, BirthdaySettings, BirthdaysChange, CalendarPreview, CalendarAddress, NewSubscription, SubscriptionChange, EventAnswer, EventChange, EventRefusal, EventRemoval, EventTimes, FoundContacts, FoundEvents, InvitationToken, InvitedUser, Locale, LoginEntry, LoginRequest, Mailbox, Message, MessageDetail, MessagePage, NewAccount, NewEvent, NewPasskeyRequest, NewSender, NewUser, NotificationSettings, OtherUser, OutboxItem, PasskeySettings, PasswordChange, PasswordReset, PasswordResetDone,
  PostalAddress, Preferences, ReceivedShare, RemovedContact, RemovedEvent, RenamedFolder, Role, SavedContact, RichText, SavedEvent, SearchRequest, Sender, SenderChange, SendRequest, SendResponse, ServerText, Share, ShareChange, ShareLogEntry, Sharing, SignInResult, Status, Upload, User, UserInvitation, UserList, UserLock, UserRole, View, ViewSummary,
} from "../apiTypes.ts";
import { addDays, startOfDay, wall } from "../calendar/dates.ts";
import { views } from "../place.ts";
import { palette } from "../themes/data.ts";
import { fakeDuplicates } from "./fakeDuplicates.ts";
import { fakeGroups } from "./fakeGroups.ts";
import { fakeLater } from "./fakeLater.ts";
import { fakeRules, type RuleOptions } from "./fakeRules.ts";
import { fakeTasks, placeOf, refOf, type MadeUpTask } from "./fakeTasks.ts";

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

const read = (path: string): unknown => JSON.parse(readFileSync(new URL(path, import.meta.url), "utf8"));
const sample = read("./sample.json") as {
  accounts: { name: string; address: string; color: number }[];
  messages: { from: string; subject: string; preview: string; account: number; unread?: boolean; starred?: boolean; attachment?: boolean }[];
  folders: Record<string, string>;
  body: string[];
  address: string;
  file: string;
};

const more = read("./madeUp.json") as {
  word: string;
  me: string;
  newsletter: { from: string; subject: string; snippet: string };
  ownFolders: string[];
  more: { account: number; folder: string; days: number; fromName: string; subject: string; snippet: string; seen?: boolean; flagged?: boolean; hasAttachments?: boolean; together?: boolean; to?: string[] }[];
  to: [string, string][];
  cc: [string, string][];
  greeting: string;
  html: string;
  htmlLine: string;
  quoted: string;
  contacts: (Partial<Pick<ContactDetails, "firstName" | "lastName" | "nickname" | "organization" | "title" | "birthday" | "note">> & {
    emails: [ContactKind, string][];
    phones: [ContactKind, string][];
    /** Its address book, the first one unless it says otherwise. */
    book?: number;
    street?: string; code?: string; city?: string; country?: string; website?: string;
  })[];
  calendars: string[];
  taskLists: string[];
  sharedTaskList: string;
  tasks: MadeUpTask[];
  addressBooks: string[];
  events: {
    eventId: number; calendarId: number; start: string; end: string; title: string; location?: string; description?: string; cancelled?: boolean;
    /** How many weeks it repeats, before and after. */
    weeks?: number;
    /** In seconds before the start. */
    reminders?: number[]; organizer?: [string, string]; attendees?: [string, string, string][]; mine?: string;
  }[];
  waiting: { to: string; subject: string };
  signature: string;
  moreAddresses: string[];
  passkeys: string[];
};

/** An answer that is an error. */
class Refused {
  readonly status: number;
  readonly body: unknown;
  constructor(status: number, body: unknown) {
    this.status = status;
    this.body = body;
  }
}
const refused = (status: number, body: unknown) => new Refused(status, body);

/** An answer that says "null". Without an answer, there is a status for it. */
const asNull = Symbol();

/** The day of the pictures in docs/ui. The browser gets the same clock, see the tests. */
export const now = Date.parse("2026-12-24T09:00:00+01:00");
const hour = 3_600_000;
const day = 24 * hour;

type Stored = Message & { html?: string; to?: string[] };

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
  /** Whose images are loaded without asking. */
  imageSenders?: string[];
  /** Passkeys are changed only after a confirmation. */
  confirmFirst?: boolean;
  /** There can be no passkeys at this address. */
  noPasskeys?: boolean;
  /** One of the passkeys may have a copy. */
  copiedPasskey?: boolean;
  /** The names of the administrators who can log in. Robin is logged in. */
  admins?: string[];
  /** Their names, and who else there is: "locked", or "invited". */
  users?: Record<string, "" | "locked" | "invited">;
  /** The backups that Scrinium makes: "off", none yet, "made", or the last one "failed". */
  backups?: "off" | "none" | "made" | "failed";
  /** The server knows its address, so there can be invitations. */
  publicUrl?: boolean;
  /** What others share with Robin. */
  received?: ReceivedShare[];
  /** Among that are the mail of Anna, to change, and a folder of Tom, to read. */
  sharedMail?: boolean;
  /** Who has something of Robin already, by "kind/id". */
  shares?: Record<string, Share[]>;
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
  /** Without one, there are no calendars and no contacts. */
  login?: boolean;
  /** Only the events with these ids. */
  events?: number[];
  hiddenCalendars?: number[];
  /** The calendar server refuses the login that worked before. */
  calendarStopped?: boolean;
  /** Address books by their id that can only be read. */
  readOnlyBooks?: number[];
  /** No calendar can be changed. */
  onlyCalendarsToRead?: boolean;
  /** So many more contacts, for a long list. */
  manyContacts?: number;
  /** Groups of contacts. With the id 0, one is only a name in its contacts. */
  groups?: Partial<ContactGroup>[];
  /** Contacts that look the same. */
  duplicates?: DuplicateContacts[];
  /** What merging says in the end. */
  merging?: { dropped?: string[]; warning?: ServerText };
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
  /** How many messages one request removes from a folder. */
  partSize?: number;
  /** Another program has marked messages as deleted, and the server removes all of them at once. */
  othersDeleted?: boolean;
};

const unchosen = { hidden: false, inInbox: false, notify: false, remind: false };

export type FakeApi = ReturnType<typeof fakeApi>;

export function fakeApi({ language = "de", theme = "", dark = false, accounts: count = 3, paused = [], readOnly = [], stopped = [], withoutPassword = [], nameless = [], google = [], secretKey = true, signedIn, imageSenders = [], confirmFirst = false, copiedPasskey = false, noPasskeys = false, tooManyAttempts = false, admins = ["robin", "tom"], users: others = { anna: "", grandpa: "locked", lucy: "invited", tom: "" }, publicUrl = true, backups = "made", received = [{ ...unchosen, id: 1, kind: "calendar", owner: "anna", name: "Choir", permission: "read", color: palette[3], hasInbox: false }], sharedMail = false, sharedCalendars = false, shares: given = {}, shareLog = [], loggedOut: out = false, setupCode = "", failing = [], remoteImages = false, long = false, conversations = true, formatting = false, notified = false, login = true, events: some, hiddenCalendars = [], calendarStopped = false, onlyCalendarsToRead = false, readOnlyBooks = [2], manyContacts = 0, groups: givenGroups = [], duplicates: givenDuplicates = [], merging = {}, photos = [], partSize = 500, othersDeleted = false, newsletters = {}, listRefuses = false, senderCheck = "real", templates = [], birthdays = {}, subscribed, tasks: withTasks = false, manyTasks = 0, later: withLater = false, sieve = {}, rulesStay = false, lists = {} }: Options = {}) {
  const word = long ? more.word : "";
  const accounts: Account[] = sample.accounts.slice(0, count).map((a, i) => ({
    id: i + 1, displayName: long && i === 0 ? `${a.name} ${word}` : a.name, email: long && i === 0 ? `robin.${word.toLowerCase()}@example.org` : a.address, color: palette[a.color], username: a.address,
    enabled: !paused.includes(i + 1), imapHost: "imap.example.org", imapPort: 993, imapSecurity: "tls", smtpHost: "smtp.example.org", smtpPort: 465, smtpSecurity: "tls", saveDrafts: true, saveSent: true,
    readOnly: readOnly.includes(i + 1), hasPassword: !withoutPassword.includes(i + 1) && !google.includes(i + 1), needsSignIn: false, authServer: "", hasRules: false,
    ...(google.includes(i + 1) ? { authMethod: "xoauth2", provider: "google" } : { authMethod: "password" }),
    senders: [
      { id: (i + 1) * 10, address: a.address, name: nameless.includes(i + 1) ? "" : more.me, signature: i === 0 ? more.signature : "", main: true, default: true, needsName: nameless.includes(i + 1) },
      ...(i === 0 ? more.moreAddresses.map((address, n) => ({ id: 11 + n, address, name: more.me, signature: "", main: false, default: false, needsName: false })) : []),
    ],
  }));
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
      { ...unchosen, id: 2, kind: "account", owner: "anna", name: "Choir office", permission: "write", accountId: 8, color: palette[4], hasInbox: true },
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
        id: r.collectionId!, name: r.name, color: r.color, readOnly: r.permission === "read", serverReadOnly: r.permission === "read", hidden: r.hidden, unreadable: 0, invitations: false, contacts: 0,
        owner: { name: r.owner, shareId: r.id, ...(r.state === "stopped" && { stopped: true }) },
      }));
  /** Calendars that hold nothing but tasks are no calendars for the pages. */
  const isTaskList = (c: { id: number }) => c.id === 83;
  const listedIn = (kind: "calendar" | "addressbook", id: number) => id < 80 || ofOthers(kind).some((c) => c.id === id && !c.hidden);
  /** Whether others share a folder with Robin, and he does not hide it. */
  const visible = (b: Mailbox) => !b.shared || received.some((r) => !r.hidden && r.accountId === b.accountId && (!r.mailboxId || r.mailboxId === b.id));
  const sharedInboxes = () => mailboxes.filter((b) => b.shared && b.role === "inbox" && visible(b) && received.some((r) => r.inInbox && r.accountId === b.accountId));

  const settings: Preferences = {
    markSeenOnOpen: true, language, contactOrder: "last", notifyDetail: "sender", formatting, conversations, reminders: true, unreadBadge: true, undoSeconds: 10, theme, colorMode: dark ? "dark" : "light", tasksInCalendar: true,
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
  /** Requests that the test wants to know about, such as "POST /api/v1/accounts/refresh". */
  const asked: string[] = [];
  /** Addresses and headers of all requests. */
  const addresses: string[] = [];

  const enabled = (m: { accountId: number }) => accounts.some((a) => a.id === m.accountId && a.enabled);
  const searched = (m: Message) => enabled(m) || mailboxes.some((b) => b.id === m.mailboxId && b.shared && visible(b));
  const roleOf = (mailboxId: number) => mailboxes.find((b) => b.id === mailboxId)!.role;
  const inView = (view: View, account: number) => (m: Message) =>
    (account ? m.accountId === account : enabled(m) || (view === "inbox" && sharedInboxes().some((b) => b.id === m.mailboxId))) && (view === "starred" ? m.flagged && !["junk", "trash"].includes(roleOf(m.mailboxId)) : roleOf(m.mailboxId) === view);
  const newest = (list: Stored[]) => [...list].sort((a, b) => b.receivedAt.localeCompare(a.receivedAt) || b.id - a.id);
  const conversationOf = (id: number) => (together.includes(id) ? messages.filter((m) => together.includes(m.id)) : messages.filter((m) => m.id === id));

  function page(list: Stored[], query: URLSearchParams | { before?: string; limit?: number }, grouped: boolean, members: boolean): MessagePage {
    const before = query instanceof URLSearchParams ? query.get("before") : query.before;
    const limit = Number(query instanceof URLSearchParams ? query.get("limit") : query.limit) || 50;
    const sorted = newest(list).filter((m, i, all) => !grouped || !members || !together.includes(m.id) || i === all.findIndex((x) => together.includes(x.id) && x.mailboxId === m.mailboxId));
    const start = before ? sorted.findIndex((m) => String(m.id) === before) + 1 : 0;
    const part = sorted.slice(start, start + limit);
    return {
      messages: part.map((m) => {
        const all = conversationOf(m.id);
        return grouped
          ? {
              ...m,
              conversation: {
                id: together.includes(m.id) ? 1 : -m.id, count: all.length, people: all.length > 1 ? [{ name: all[0].fromName, me: false }, { name: more.me, me: true }] : [{ name: m.fromName, me: false }],
                members: members ? newest(all).filter((x) => x.mailboxId === m.mailboxId).map(({ id, seen, flagged }) => ({ id, seen, flagged })) : [],
              },
            }
          : m;
      }),
      nextCursor: start + limit < sorted.length ? String(part.at(-1)!.id) : "",
    };
  }

  function counted(): Mailbox[] {
    return mailboxes.filter(visible).map((b) => ({ ...b, unread: messages.filter((m) => m.mailboxId === b.id && !m.seen).length }));
  }

  function summaries(): ViewSummary[] {
    return views.flatMap((view) => {
      const parts = accounts
        .filter((a) => a.enabled && mailboxes.some((b) => b.accountId === a.id && (view === "starred" || b.role === view)))
        .map((a) => ({ accountId: a.id, unread: messages.filter(inView(view, a.id)).filter((m) => !m.seen).length }));
      const others = view === "inbox" ? sharedInboxes().map((b) => ({ mailboxId: b.id, unread: messages.filter((m) => m.mailboxId === b.id && !m.seen).length })) : [];
      const all = [...parts, ...others];
      return all.length > 0 ? [{ view, unread: all.reduce((sum, p) => sum + p.unread, 0), accounts: parts, ...(others.length > 0 && { shared: others }) }] : [];
    });
  }

  function search({ query, view, accountId = 0, mailboxId, keep = [], ...rest }: SearchRequest): MessagePage {
    const words = query.toLowerCase().split(/\s+/).filter(Boolean);
    const fits = (m: Stored) =>
      keep.includes(m.id) ||
      words.every((w) => (w === "is:unread" ? !m.seen : w === "is:flagged" ? m.flagged : w === "has:attachment" ? m.hasAttachments : `${m.subject} ${m.fromName} ${m.fromAddr} ${(m.to ?? []).join(" ")} ${m.snippet}`.toLowerCase().includes(w)));
    const where = view ? inView(view, accountId) : mailboxId ? (m: Stored) => m.mailboxId === mailboxId : (m: Stored) => searched(m) && !["junk", "trash"].includes(roleOf(m.mailboxId));
    return page(messages.filter((m) => where(m) && fits(m)), rest, true, false);
  }

  function detail(m: Stored): MessageDetail {
    const first = m.id === 1001;
    const people = (list: [string, string][]) => list.map(([name, addr]) => ({ name, addr }));
    return {
      id: m.id, ref: refOf(m.id), mailboxId: m.mailboxId, accountId: m.accountId, subject: m.subject, from: [{ name: m.fromName, addr: m.fromAddr }],
      to: first ? people(more.to) : [{ name: more.me, addr: accounts.find((a) => a.id === m.accountId)?.email ?? "choir@example.org" }], cc: first ? people(more.cc) : [], date: m.receivedAt,
      text: first ? sample.body.join("\n\n") : `${m.snippet}\n\n${more.greeting}\n${m.fromName}`, earlierText: "", html: m.id === 1002 ? more.html + more.htmlLine.repeat(30) : "",
      remoteImages: remoteImages && m.id === 1002 ? 2 : 0, attachments: first || m.hasAttachments ? [{ id: "2", name: first ? sample.file : `${m.subject.replace(/[^\p{L}\d ]/gu, "")}.pdf`, type: "application/pdf", size: 48_000 }] : [],
      incomplete: false, draft: roleOf(m.mailboxId) === "drafts" && accounts.some((a) => a.id === m.accountId && !a.readOnly), invitation: false, senderCheck: remoteImages ? "noServer" : senderCheck, senderListed: false, origin: { returnPath: "", server: "", spf: "", dkim: "", dmarc: "" },
      ...(lists[m.id] && { listId: lists[m.id] }),
      ...(newsletters[m.id] && roleOf(m.mailboxId) !== "junk" && { unsubscribe: { oneClick: false, host: "", page: "", mail: "", ...newsletters[m.id] } }),
    };
  }

  function act({ ids, action, mailboxId }: ActionRequest): ActionResults {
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
    streams.forEach((s) => s.write(`event: ${event}\ndata: ${JSON.stringify(data)}\n\n`));
  }

  const status = (id: number): AccountStatus => ({
    accountId: id, state: stopped.includes(id) ? "stopped" : accounts.find((a) => a.id === id)?.enabled ? "idle" : "paused", lastSuccess: new Date(now).toISOString(),
    ...(stopped.includes(id) && { lastError: [{ code: "loginRefused", text: "The server refused the login." }] as AccountStatus["lastError"] }),
  });

  let lastEntry = 0;
  const entries = (list: [ContactKind, string][]): ContactEntry[] => list.map(([kind, value]) => ({ id: `e${++lastEntry}`, kind, label: "", value, preferred: false }));
  const nameOf = (c: Pick<ContactDetails, "firstName" | "lastName" | "organization">) => [c.firstName, c.lastName].filter(Boolean).join(" ") || c.organization;
  const contacts: ContactDetails[] = more.contacts.map(({ emails, phones, book = 1, street = "", code = "", city = "", country = "", website, ...c }, i) => {
    const wordy = long && i === 0;
    const fields = { firstName: "", lastName: "", middleName: "", prefix: "", suffix: "", nickname: "", organization: "", department: "", title: "", birthday: "", note: "", ...c, ...(wordy && { lastName: `${c.lastName} ${word}`, organization: word, note: word }) };
    return {
      ...fields, id: i + 1, addressBookId: book, etag: "1", hasPhoto: photos.includes(i + 1), name: nameOf(fields),
      emails: entries(wordy ? [["home", `anna.${word.toLowerCase()}@example.org`], ...emails] : emails), phones: entries(phones), websites: entries(website ? [["", website + (wordy ? `/${word}` : "")]] : []),
      addresses: street ? [{ id: `e${++lastEntry}`, kind: "home", label: "", street: wordy ? `${word} 4` : street, code, city, region: "", country, preferred: false }] : [],
    };
  });
  for (let i = 0; i < manyContacts; i++) {
    const { from } = more.newsletter;
    contacts.push({ ...contacts[9], id: 100 + i, addressBookId: 1, firstName: String(i + 1).padStart(4, "0"), lastName: from, name: `${from} ${String(i + 1).padStart(4, "0")}` });
  }
  /** As in the list, with less. */
  const listed = ({ emails, phones, id, addressBookId, name, firstName, lastName, nickname, organization, hasPhoto }: ContactDetails): Contact => ({
    id, addressBookId, name, firstName, lastName, nickname, organization, hasPhoto, emails: emails.map((e) => e.value), phones: phones.map((e) => e.value),
  });
  const addressBooks = more.addressBooks.map((name, i) => ({ id: i + 1, name: long && i === 0 ? `${name} ${word}` : name, readOnly: readOnlyBooks.includes(i + 1), serverReadOnly: false, hidden: false, contacts: 0, unreadable: 0 }));
  let removedContact: ContactDetails | undefined;
  /** Takes over what the form has sent. */
  function changeContact(c: ContactDetails, change: Partial<ContactChange>): SavedContact {
    const { emails = [], phones = [], websites = [], addresses = [], addressBookId, etag: _, photo, ...rest } = change;
    Object.assign(c, rest, photo !== undefined && { hasPhoto: photo !== "" }, addressBookId && { addressBookId });
    const merge = <T extends { id: string }>(list: T[], changes: (Partial<T> & { id: string; remove: boolean })[]) => [
      ...list.flatMap((e) => {
        const now = changes.find((x) => x.id === e.id);
        return now?.remove ? [] : [{ ...e, ...now }];
      }),
      ...changes.filter((x) => !x.id).map((x) => ({ ...x, id: `e${++lastEntry}` }) as unknown as T),
    ];
    c.emails = merge<ContactEntry>(c.emails, emails);
    c.phones = merge<ContactEntry>(c.phones, phones);
    c.websites = merge<ContactEntry>(c.websites, websites);
    c.addresses = merge<PostalAddress>(c.addresses, addresses);
    c.name = nameOf(c);
    c.etag = String(Number(c.etag) + 1);
    publish("contacts.changed", {});
    return { contact: c };
  }
  /** What the server says if a contact is not as it was when the form was opened. */
  const conflict = (current: ContactDetails | null) => refused(409, { error: [{ code: "contactConflict", text: "Someone else has changed it." }], reason: current ? "changed" : "deleted", current } satisfies ContactRefusal);
  /** The latest messages from a contact and to them, as the server finds them. */
  function messagesWith(c: ContactDetails): ContactMessage[] {
    const wanted = c.emails.map((e) => e.value.toLowerCase());
    const people = (m: Stored) => [m.fromAddr, ...(m.to ?? [])].map((a) => a.toLowerCase());
    return newest(messages.filter((m) => enabled(m) && !["junk", "trash", "drafts"].includes(roleOf(m.mailboxId)) && people(m).some((a) => wanted.includes(a))))
      .slice(0, 5)
      .map(({ id, mailboxId, accountId, subject, receivedAt }) => ({ id, mailboxId, accountId, subject, receivedAt, sent: roleOf(mailboxId) === "sent" }));
  }
  const calendars: Calendar[] = more.calendars.map((name, i) => ({
    id: i + 1, name: long && i === 0 ? `${name} ${word}` : name, color: palette[i], readOnly: onlyCalendarsToRead || i === 2, serverReadOnly: onlyCalendarsToRead || i === 2, hidden: hiddenCalendars.includes(i + 1), unreadable: 0, invitations: i === 0,
  }));
  const davStatus = (): DAVStatus | null =>
    login ? { state: calendarStopped ? "stopped" : "idle", lastSuccess: new Date(now).toISOString(), ...(calendarStopped && { lastError: [{ code: "loginRefused", text: "The server refused the login." }] as AccountStatus["lastError"] }) } : null;
  const taskLists: Calendar[] = (withTasks ? more.taskLists : []).map((name, i) => ({ id: 71 + i, name: long && i === 0 ? `${name} ${word}` : name, color: palette[i + 1], readOnly: false, serverReadOnly: false, hidden: false, unreadable: 0, invitations: false }));
  const born: BirthdaySettings = { shown: false, hidden: false, remind: "", ...birthdays };
  const feeds: Calendar[] = [];
  const feed = (name: string, color: string): Calendar => ({ id: 60 + feeds.length, name, color, readOnly: true, serverReadOnly: true, hidden: false, unreadable: 0, invitations: false, subscription: { host: "holidays.example.org", remind: false, lastSuccess: new Date(now).toISOString() } });
  if (subscribed) {
    feeds.push(feed(long ? `School holidays ${word}` : "School holidays", palette[4]));
  }
  if (subscribed === "fails") {
    Object.assign(feeds[0], { unreadable: 2, subscription: { ...feeds[0].subscription, lastSuccess: new Date(now - 3 * day).toISOString(), lastError: [{ code: "feedNoAnswer", values: { host: "holidays.example.org" }, text: "holidays.example.org does not answer." }] } });
  }
  const zone = "Europe/Berlin";
  /** What a clock on the wall says there, such as 2026-12-24T17:00. */
  const local = (iso: string) => {
    const { day, minutes } = wall(Date.parse(iso), zone);
    return `${day}T${String(Math.floor(minutes / 60)).padStart(2, "0")}:${String(minutes % 60).padStart(2, "0")}`;
  };
  const moment = (text: string, zone: string) => new Date(startOfDay(text.slice(0, 10), zone) + (Number(text.slice(11, 13)) * 60 + Number(text.slice(14, 16))) * 60_000).toISOString();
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
    lists: taskLists, received: () => ofOthers("calendar").filter(isTaskList), many: manyTasks, status: davStatus, color: palette[4], publish, refused, moment, now,
  });
  const events: CalendarEventDetails[] = more.events.filter((e) => some?.includes(e.eventId) ?? true).flatMap(({ weeks = 0, reminders = [], organizer, attendees = [], mine, ...e }) => {
    const allDay = !e.start.includes("T");
    const person = (name: string, addr: string, status: string) => ({ name, addr, status, optional: false, comment: "", told: "" as const });
    return Array.from({ length: 2 * weeks + 1 }, (_, i): CalendarEventDetails => {
      const at = (iso: string) => (allDay ? iso : new Date(Date.parse(iso) + (i - weeks) * 7 * day).toISOString());
      const [start, end] = [at(e.start), at(e.end)];
      return {
        location: "", description: "", cancelled: false, ...e, title: long && e.eventId === 1 ? `${e.title} ${word}` : e.title, start, end, key: weeks ? start : "", allDay, repeats: weeks > 0, declined: false, incomplete: false,
        url: "", timeZone: allDay ? "" : zone, recurrence: weeks ? "FREQ=WEEKLY" : "", organizer: organizer ? person(...organizer, "") : null, attendees: attendees.map((a) => person(...a)),
        reminders: reminders.map((secondsBefore) => ({ secondsBefore })), times: { allDay, start: allDay ? start : local(start), end: allDay ? end : local(end), timeZone: allDay ? "" : zone },
        etag: "1", mine: mine ? { address: accounts[0]?.email ?? "", senderId: 10, status: mine } : null, fixed: !!organizer, senderId: 0, canFollow: weeks > 0 && i > 0, unsent: 0,
      };
    });
  });
  if (sharedCalendars) {
    const at = (id: number, calendarId: number, title: string, start: string, end: string, change: Partial<CalendarEventDetails> = {}): CalendarEventDetails => ({
      ...events[0], eventId: id, calendarId, title, start, end, key: "", repeats: false, recurrence: "", location: "", description: "", attendees: [], organizer: null, mine: null, senderId: 0, reminders: [], canFollow: false,
      times: { allDay: false, start: local(start), end: local(end), timeZone: zone }, ...change,
    });
    const tom = { name: "Tom", addr: "tom@example.org", status: "accepted", optional: false, comment: "", told: "" as const };
    events.push(
      at(801, 81, "Rehearsal", "2026-12-24T09:00:00Z", "2026-12-24T10:00:00Z", { reminders: [{ secondsBefore: 900 }] }),
      at(802, 81, "Board meeting", "2026-12-24T11:00:00Z", "2026-12-24T12:00:00Z", { organizer: { ...tom, name: "Anna", addr: "anna@example.org" }, attendees: [tom] }),
      at(821, 82, "", "2026-12-24T13:00:00Z", "2026-12-24T14:00:00Z", { busy: true, key: "2026-12-24T13:00:00Z" }),
      at(822, 82, "Surgery hours", "2026-12-24T15:00:00Z", "2026-12-24T16:00:00Z"),
    );
    contacts.push({ ...contacts[0], id: 901, addressBookId: 91, firstName: "Clara", lastName: "Wells", name: "Clara Wells", organization: "", hasPhoto: false, emails: entries([["home", "clara.wells@example.org"]]), phones: [] });
  }
  const passkeys = more.passkeys.map((name, i) => ({ id: i + 1, name, createdAt: new Date(now - 30 * day).toISOString(), lastUsedAt: i === 0 ? new Date(now - day).toISOString() : "", elsewhere: false, copied: copiedPasskey && i === 0 }));
  const silent: number[] = [];
  const logins = [{ id: 2, userAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 19_0 like Mac OS X) Version/19.0 Mobile Safari/604.1", createdAt: new Date(now - 9 * day).toISOString(), lastSeenAt: new Date(now - day).toISOString(), method: "passkey", current: false }] satisfies LoginEntry[];
  let user = login ? "robin" : "";
  let lastId = 100;
  const text = (code: ServerText[number]["code"], text: string) => [{ code, text }] as ServerText;
  let result: SignInResult | null = signedIn ? { accountId: 1, ...(signedIn === "badly" && { error: text("signInUsed", "This sign-in has ended.") }) } : null;
  let removed: CalendarEventDetails[] = [];
  const found = (id: number, key: string | null) => events.find((e) => e.eventId === id && (!key || e.key === key));
  /** Takes over what the form has sent. */
  function change(e: CalendarEventDetails, { title, location, description, times, reminder, calendarId }: Partial<NewEvent>) {
    Object.assign(e, title != null && { title }, location != null && { location }, description != null && { description }, calendarId && { calendarId }, reminder && { reminders: reminder.secondsBefore === null ? [] : [{ secondsBefore: reminder.secondsBefore }] });
    if (times) {
      Object.assign(e, { times, allDay: times.allDay, timeZone: times.timeZone, start: times.allDay ? times.start : moment(times.start, times.timeZone), end: times.allDay ? times.end : moment(times.end, times.timeZone) });
    }
    publish("calendar.changed", {});
    return { event: e } satisfies SavedEvent;
  }
  let loggedOut = out || setupCode !== "";
  const shares = new Map(Object.entries(given));
  const people = ["robin", ...Object.keys(others)].map((name, i) => ({
    id: i + 1, name, admin: admins.includes(name), locked: others[name] === "locked",
    lastSeenAt: ["locked", "invited"].includes(others[name]) ? "" : new Date(now - i * 5 * hour).toISOString(),
    invitedUntil: others[name] === "invited" ? new Date(now + 5 * day).toISOString() : "",
  }));
  let lastUser = people.length;
  /** Who is logged in. */
  let mine = 1;
  const whoAmI = (): User => {
    const { id, name, admin } = people.find((u) => u.id === mine)!;
    return { id, name, admin };
  };
  /** Links that work, by their tokens. */
  const links = new Map<string, number>();
  const userList = (): UserList => {
    const working = people.filter((u) => u.admin && !u.locked && !u.invitedUntil);
    return {
      users: people.map((u) => ({ ...u, lastAdmin: working.length === 1 && working[0] === u })).sort((a, b) => a.name.localeCompare(b.name)),
      ...(!publicUrl && { noInvitations: text("invitationsNeedAddress", "Invitations need the address that users open. Whoever runs Scrinium has to set SCRINIUM_PUBLIC_URL.") }),
    };
  };
  function inviteUser(id: number): UserInvitation {
    links.forEach((user, token) => user === id && links.delete(token));
    const token = `made-up-link-${++lastId}`.padEnd(43, "x");
    links.set(token, id);
    const expiresAt = new Date(now + 7 * day).toISOString();
    people.find((u) => u.id === id)!.invitedUntil = expiresAt;
    return { link: `https://mail.example.org/invite#${token}`, expiresAt };
  }
  const invited = (token: string) => people.find((u) => u.id === links.get(token));
  const inviteOver = () => refused(404, { error: text("inviteOver", "This invitation does not work any more. Ask an administrator of Scrinium for a new one.") });
  const userLocked = () => refused(403, { error: text("userLocked", "Your user is locked. An administrator of Scrinium can unlock it.") });
  /** What only administrators may do, and for some of it after a confirmation. */
  function manage(method: string, path: string, body: unknown): unknown {
    const [, , , of, what] = path.split("/");
    const u = people.find((p) => p.id === Number(of));
    const change = (body ?? {}) as Partial<NewUser & PasswordReset & UserLock & UserRole>;
    if (!whoAmI().admin) {
      return refused(403, { error: text("onlyAdministrators", "Only administrators can do that.") });
    }
    if (path === "/admin/backups") {
      return {
        enabled: backups !== "off", size: 0,
        ...((backups === "made" || backups === "failed") && { lastAt: new Date(now - day).toISOString(), size: 74_300_000 }),
        ...(backups === "failed" && { error: text("backupNoRoom", "There is not enough free space for a backup.") }),
      } satisfies BackupState;
    }
    if (method === "GET") {
      return userList();
    }
    if (of && !u) {
      return refused(404, { error: text("noSuchUser", "This user does not exist any more.") });
    }
    if (method === "POST" && what !== "admin" && change.password === undefined && !publicUrl) {
      return refused(409, { error: userList().noInvitations });
    }
    if (confirmFirst && (method !== "PUT" && (of || change.admin) || (what === "admin" && change.admin))) {
      return refused(403, { error: text("confirmFirst", "Confirm first who you are.") });
    }
    if (userList().users.some((l) => l.lastAdmin && l.id === u?.id) && (method === "DELETE" || change.locked || change.admin === false || (what === "password" && change.password === undefined))) {
      return refused(409, { error: text("lastAdministrator", "This is the last administrator who can log in. Make someone else an administrator first.") });
    }
    if (!u) {
      if (people.some((p) => p.name === change.name)) {
        return refused(409, { error: text("userExists", "There is a user with this name already.") });
      }
      const id = ++lastUser;
      people.push({ id, name: change.name!, admin: !!change.admin, locked: false, lastSeenAt: "", invitedUntil: "" });
      return { id, ...(change.password === undefined && { invitation: inviteUser(id) }) } satisfies CreatedUser;
    }
    switch (what) {
      case "invitation": return inviteUser(u.id);
      case "password": u.lastSeenAt = u.invitedUntil = ""; return { ...(change.password === undefined && { invitation: inviteUser(u.id) }) } satisfies PasswordResetDone;
      case "locked": Object.assign(u, { locked: change.locked, ...(change.locked && { lastSeenAt: "" }) }); break;
      case "admin": u.admin = change.admin!; break;
      default:
        people.splice(people.indexOf(u), 1);
        if (u.id === mine) {
          loggedOut = true;
        }
        return { notice: text("userDeleted", "Scrinium has deleted everything it had of this user. Their mail stays on the mail servers, and their calendars and contacts on the calendar server. Their user on the calendar server has to be removed there.") } satisfies DeletedUser;
    }
    if (u.id === mine && u.locked) {
      loggedOut = true;
    }
    return null;
  }
  /** Of the user who is logged in. */
  const password = "geheim";
  const wait = () => refused(429, { error: text("tooManyAttempts", "Too many failed attempts."), retryAfterSeconds: 30 });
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
    if (loggedOut && !/^\/(auth|invite|setup)(\/|$)/.test(path)) {
      return refused(401, { error: text("notLoggedIn", "Not logged in.") });
    }
    const aboutLater = later.answer(method, path, body);
    if (aboutLater) {
      return aboutLater.body;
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
    if (path.startsWith("/admin/")) {
      return manage(method, path, body);
    }
    // The kind in it is no number.
    const [, kind, target, whom] = /^\/shares\/(\w+)\/(\d+)(?:\/(\d+))?$/.exec(path) ?? [];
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
      const u = people.find((p) => p.id === Number(whom))!;
      shares.set(key, [...rest, ...(method === "PUT" ? [{ id: u.id, name: u.name, permission, locked: u.locked }] : [])].sort((a, b) => a.name.localeCompare(b.name)));
      return null;
    }
    switch (`${method} ${path.replace(/\/\d+(?=\/|$)/g, "/#")}`) {
      case "GET /auth/me": return !loggedOut ? whoAmI() : refused(401, { error: setupCode ? text("setupNeeded", "There is no user yet.") : text("notLoggedIn", "Not logged in.") });
      case "GET /preferences": return settings;
      case "GET /users": return people.filter((u) => u.id !== mine && !u.locked).map(({ id, name }): OtherUser => ({ id, name }));
      case "GET /shared": return received;
      case "PATCH /shared/#": Object.assign(received.find((r) => r.id === id)!, body); publish("shares.changed", {}); return null;
      case "PATCH /preferences": return Object.assign(settings, body);
      case "GET /status": return { version: "v0.11.0", schemaVersion: 29, accounts: accounts.length, hasSecretKey: secretKey, maxUploadBytes: 25_000_000 } satisfies Status;
      case "GET /accounts": return accounts;
      case "POST /accounts": {
        const { password: _, ...fields } = body as NewAccount;
        const a: Account = { ...fields, displayName: fields.displayName || fields.email, id: ++lastId, hasPassword: true, authMethod: "password", needsSignIn: false, authServer: "", hasRules: false, senders: [{ id: ++lastId, address: fields.email, name: "", signature: "", main: true, default: true, needsName: true }] };
        accounts.push(a);
        return a;
      }
      case "PATCH /accounts/#": {
        const { password, ...fields } = body as Partial<AccountChange>;
        const a = accounts.find((a) => a.id === id);
        return a && Object.assign(a, fields, password && { hasPassword: true });
      }
      case "DELETE /accounts/#": accounts.splice(accounts.findIndex((a) => a.id === id), 1); return null;
      case "POST /accounts/test": return { imap: { ok: true }, smtp: { ok: false, error: text("loginRefused", "The server refused the login.") } } satisfies AccountTestResult;
      case "GET /accounts/#/auth-server": return { server: "mx.example.org", messages: 20, named: 18 } satisfies AuthServer;
      case "PUT /accounts/#/auth-server": accounts.find((a) => a.id === Number(path.split("/")[2]))!.authServer = (body as { server: string }).server; return null;
      case "POST /accounts/#/senders": {
        const s: Sender = { ...(body as NewSender), id: ++lastId, main: false, default: false, needsName: false };
        accounts.find((a) => a.id === id)!.senders.push(s);
        return s;
      }
      case "PATCH /accounts/#/senders/#": {
        const { senders } = accounts.find((a) => a.id === Number(path.split("/")[2]))!;
        const s = senders.find((s) => s.id === Number(path.split("/").at(-1)))!;
        const change = body as SenderChange;
        if (change.default) {
          senders.forEach((other) => (other.default = false));
        }
        return Object.assign(s, change, change.name !== undefined && { needsName: false });
      }
      case "DELETE /accounts/#/senders/#": {
        const { senders } = accounts.find((a) => a.id === Number(path.split("/")[2]))!;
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
          drafts.push({ id: ++lastDraft, accountId: 1, senderId: 10, to: newsletters[id].mail ?? "", cc: "", bcc: "", rich: null, subject: "unsubscribe", text: "", attachments: [], images: [], updatedAt: new Date(now).toISOString(), notice: "" });
          return { draftId: lastDraft } satisfies UnsubscribeAnswer;
        }
        newsletters[id].done = { way, at: new Date(now).toISOString() };
        return {} satisfies UnsubscribeAnswer;
      }
      case "POST /messages/actions": return act(body as ActionRequest);
      case "GET /messages/#": return message && detail(message);
      case "GET /messages/#/conversation": return message && conversationOf(id).map((m): ConversationMessage => ({ ...m, me: roleOf(m.mailboxId) === "sent" }));
      case "POST /messages/#/opened":
        if (message && !message.seen) {
          message.seen = true;
          publish("mailbox.changed", { accountId: message.accountId, mailboxId: message.mailboxId });
        }
        return null;
      case "POST /search": return search(body as SearchRequest);
      case "POST /search/contacts": return { contacts: contacts.filter((c) => c.name.toLowerCase().includes((body as SearchRequest).query.toLowerCase())).map(listed), more: false, skipped: false } satisfies FoundContacts;
      case "POST /search/calendar": return { events: [], more: false, skipped: false } satisfies FoundEvents;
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
        const accountId = from.accountId ?? accounts.find((a) => a.id === answered?.accountId)?.id ?? 1; // nobody writes for others
        const d: Draft = {
          id: ++lastDraft, accountId, senderId: from.senderId ?? accountId * 10, to: answered && from.mode !== "forward" ? `${answered.fromName} <${answered.fromAddr}>` : "", cc: "", bcc: "", rich: null,
          subject: answered ? `${from.mode === "forward" ? "Fwd" : "Re"}: ${answered.subject}` : "", text: answered ? more.quoted : "", attachments: [], images: [], updatedAt: new Date(now).toISOString(), notice: "",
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
        if (!d.to.includes("@")) {
          drafts.push(d);
          return refused(400, { error: text("noRecipient", "Enter at least one recipient.") });
        }
        const outboxId = ++lastId;
        queued.set(outboxId, d);
        if (at) {
          outbox.push({ id: outboxId, accountId: d.accountId, to: d.to, subject: d.subject, state: "queued", attempts: 0, nextAttemptAt: at, createdAt: new Date(now).toISOString(), editable: true, scheduledAt: at, senderId: d.senderId });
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
      case "GET /addresses": return contacts.filter((c) => c.name.toLowerCase().includes(query.get("q")!.toLowerCase())).flatMap((c) => c.emails.map((e) => ({ name: c.name, addr: e.value })));
      case "POST /auth/logout": loggedOut = true; return null;
      case "POST /auth/login":
        mine = people.find((u) => u.name === (body as LoginRequest).name)?.id ?? 1;
        loggedOut = false;
        return whoAmI();
      case "POST /setup": {
        const { code, name, password } = body as FirstUser;
        if (!setupCode) {
          return refused(404, { error: text("setupOver", "There is a user already.") });
        }
        if (tooManyAttempts) {
          return wait();
        }
        if (code.replace(/[^\w]/g, "").toUpperCase() !== setupCode.replaceAll("-", "")) {
          return refused(403, { error: text("wrongSetupCode", "This is not the setup code.") });
        }
        if (password.length < 12) {
          return refused(400, { error: text("passwordTooShort", "Too short.") });
        }
        people[0].name = name;
        mine = people[0].id;
        setupCode = "";
        loggedOut = false;
        return whoAmI();
      }
      case "POST /invite/name": {
        const u = invited((body as InvitationToken).token);
        return tooManyAttempts ? wait() : !u ? inviteOver() : u.locked ? userLocked() : ({ name: u.name } satisfies InvitedUser);
      }
      case "POST /invite": {
        const { token } = body as ChosenPassword;
        const u = invited(token);
        if (!u || u.locked) {
          return u ? userLocked() : inviteOver();
        }
        links.delete(token);
        u.invitedUntil = "";
        mine = u.id;
        loggedOut = false;
        publish("session.ended", {}); // where they were logged in before
        return whoAmI();
      }
      case "GET /image-senders": return imageSenders;
      case "DELETE /image-senders": imageSenders = imageSenders.filter((a) => a !== (body as { address: string }).address); return null;
      case "GET /notifications": return { publicKey: secretKey ? "made-up" : "", devices: notified ? [{ id: 1, name: "Chrome", createdAt: new Date(now).toISOString(), lastSentAt: "", current: true }] : [], silent } satisfies NotificationSettings;
      case "PUT /notifications/accounts/#": silent.splice(0, silent.length, ...silent.filter((a) => a !== Number(path.split("/").at(-1))), ...((body as { notify: boolean }).notify ? [] : [Number(path.split("/").at(-1))])); return null;
      case "GET /oauth/providers": return google.length > 0 ? [{ id: "google", name: "Google" }] : [];
      case "POST /oauth/google/start": return { url: "/settings/accounts?signin" };
      case "GET /oauth/result": {
        const told = result;
        result = null; // only once
        return told ? told : { [asNull]: true };
      }
      case "POST /auth/confirm": confirmFirst = false; return null;
      case "POST /password":
        if (tooManyAttempts) {
          return wait();
        }
        if ((body as PasswordChange).old !== password) {
          return refused(400, { error: text("wrongPassword", "That is not your password.") });
        }
        logins.length = 0;
        return null;
      case "GET /auth/passkeys": return { passkeys, ...(noPasskeys && { problem: text("passkeyInsecure", "Passkeys need https.") }) } satisfies PasskeySettings;
      case "POST /auth/passkeys/options": return { challenge: "bWFkZXVw", rpId: "localhost", algorithms: [-7], existing: [], userHandle: "bWFkZXVw", userName: whoAmI().name } satisfies NewPasskeyRequest;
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
      case "GET /dav/account": return { configured: true, username: user, needsPassword: false } satisfies DAVAccount;
      case "PUT /dav/account": user = (body as DAVLogin).username; return { configured: true, username: user, needsPassword: false } satisfies DAVAccount;
      case "DELETE /dav/account": user = ""; return null;
      case "GET /calendars": return { calendars: [...(login ? calendars : []), ...feeds, ...(born.shown ? [{ id: 0, name: "", color: palette[3], readOnly: true, serverReadOnly: true, hidden: born.hidden, unreadable: 0, invitations: false, birthdays: true }] : []), ...ofOthers("calendar").filter((c) => !isTaskList(c))], birthdays: { ...born }, status: davStatus() } satisfies Calendars;
      case "PATCH /calendars/#": Object.assign([...calendars, ...feeds, ...taskLists].find((c) => c.id === id)!, body); return null;
      case "DELETE /calendars/#": taskLists.splice(taskLists.findIndex((c) => c.id === id), 1); return null;
      case "PATCH /calendars/birthdays": Object.assign(born, body as Partial<BirthdaysChange>); publish("calendar.changed", {}); return null;
      case "POST /calendars/subscriptions/look":
        if (!(body as CalendarAddress).address.startsWith("https://")) {
          return refused(400, { error: text("feedAddress", "Enter an address that begins with https:// or webcal://.") });
        }
        return { name: "School holidays", color: "", host: "holidays.example.org", events: 12, leftOut: 1 } satisfies CalendarPreview;
      case "POST /calendars/subscriptions": {
        const { name, color } = body as NewSubscription;
        feeds.push(feed(name, color));
        return null;
      }
      case "PATCH /calendars/subscriptions/#": {
        const c = feeds.find((f) => f.id === Number(path.split("/").at(-1)))!;
        const { remind, ...look } = body as Partial<SubscriptionChange>;
        Object.assign(c, look, { subscription: { ...c.subscription!, ...(remind != null && { remind }) } });
        return null;
      }
      case "DELETE /calendars/subscriptions/#": feeds.splice(feeds.findIndex((f) => f.id === Number(path.split("/").at(-1))), 1); return null;
      case "GET /calendar/events": {
        const [from, to] = [query.get("from")!, query.get("to")!].map((t) => Date.parse(t));
        const asked = query.get("timeZone")!;
        const inside = (e: CalendarEventDetails) => (e.allDay ? startOfDay(e.start, asked) < to && startOfDay(e.end, asked) > from : Date.parse(e.start) < to && Date.parse(e.end) > from);
        const found: CalendarPeriod["events"] = events.filter((e) => inside(e) && listedIn("calendar", e.calendarId) && (login || e.calendarId > 80));
        const wholeDay = { eventId: 0, allDay: true, location: "", cancelled: false, declined: false, incomplete: false };
        if (feeds.length > 0) {
          found.push({ ...wholeDay, eventId: 950, calendarId: feeds[0].id, key: "", title: "Winter break", start: "2026-12-23", end: "2027-01-07", repeats: false });
        }
        for (const c of born.shown ? contacts : []) {
          const [year, date] = c.birthday.startsWith("--") ? [0, c.birthday.slice(2)] : [Number(c.birthday.slice(0, 4)), c.birthday.slice(5)];
          for (const y of c.birthday ? [2026, 2027] : []) {
            const start = `${y}-${date}`;
            if (startOfDay(start, asked) < to && startOfDay(addDays(start, 1), asked) > from) {
              found.push({ ...wholeDay, calendarId: 0, key: `${c.id}:${start}`, title: c.name, start, end: addDays(start, 1), repeats: true, birthday: { contactId: c.id, age: year ? y - year : 0 } });
            }
          }
        }
        return { events: found, truncated: false } satisfies CalendarPeriod;
      }
      case "POST /calendar/events": {
        const e: CalendarEventDetails = { ...events[0], eventId: 1000 + events.length, key: "", repeats: false, recurrence: "", organizer: null, attendees: [], mine: null, url: "", cancelled: false, canFollow: false };
        events.push(e);
        return change(e, body as NewEvent);
      }
      case "GET /calendar/events/#": return found(Number(path.split("/").at(-1)), query.get("key"));
      case "PUT /calendar/events/#": {
        const { etag, key, only, following, notify, times } = body as EventChange;
        const e = found(Number(path.split("/").at(-1)), only || following ? key : null) ?? found(Number(path.split("/").at(-1)), null);
        if (e?.etag !== etag) {
          return refused(409, { error: text("eventConflict", "Someone else has changed it."), reason: e ? "changed" : "deleted", current: e ?? null } satisfies EventRefusal);
        }
        const others = e.senderId ? e.attendees.filter((a) => a.addr !== e.organizer?.addr) : [];
        if (times && !notify && others.length > 0) {
          return refused(409, { error: text("eventConflict", "The participants have to know."), reason: "notify", current: null, notices: others.map(({ name, addr }) => ({ name, addr, kind: "update" })) } satisfies EventRefusal);
        }
        if (times && !times.allDay && !only) {
          // The others of the series go as far as this one.
          const by = (start: keyof Pick<EventTimes, "start" | "end">) => Date.parse(moment(times[start], times.timeZone)) - Date.parse(e[start]);
          const [first, last] = [by("start"), by("end")];
          events.filter((x) => x !== e && x.eventId === e.eventId && x.start > e.start).forEach((x) => {
            const [start, end] = [new Date(Date.parse(x.start) + first).toISOString(), new Date(Date.parse(x.end) + last).toISOString()];
            Object.assign(x, { start, end, key: start, times: { ...times, start: local(start), end: local(end) } });
          });
        }
        events.forEach((x) => x.eventId === e.eventId && (x.etag = String(Number(etag) + 1)));
        const saved = change(e, body as EventChange);
        if (e.repeats && !only) {
          e.key = e.start;
        }
        return saved;
      }
      case "DELETE /calendar/events/#": {
        const { key, only } = body as EventRemoval;
        removed = events.filter((e) => e.eventId === Number(path.split("/").at(-1)) && (!only || e.key === key));
        removed.forEach((e) => events.splice(events.indexOf(e), 1));
        publish("calendar.changed", {});
        return { undo: "1" } satisfies RemovedEvent;
      }
      case "POST /calendar/events/undo": events.push(...removed); return { event: removed[0] } satisfies SavedEvent;
      case "POST /calendar/events/#/answer": {
        const e = events.find((x) => x.eventId === Number(path.split("/")[3]))!;
        Object.assign(e, { mine: { ...e.mine!, status: (body as EventAnswer).decision } });
        publish("calendar.changed", {});
        return { undo: "" } satisfies AnsweredInvitation;
      }
      case "GET /address-books": return { addressBooks: [...(login ? addressBooks : []), ...ofOthers("addressbook")].map((b) => ({ ...b, contacts: contacts.filter((c) => c.addressBookId === b.id).length })), status: login ? { state: "idle", lastSuccess: new Date(now).toISOString() } : null } satisfies AddressBooks;
      case "PATCH /address-books/#": Object.assign(addressBooks.find((b) => b.id === Number(path.split("/").at(-1)))!, body); return null;
      case "GET /contacts": return contacts.filter((c) => listedIn("addressbook", c.addressBookId) && (login || c.addressBookId > 80)).map(listed);
      case "POST /contacts": {
        const c: ContactDetails = { ...contacts[9], id: 1000 + contacts.length, etag: "0", firstName: "", lastName: "", emails: [], phones: [] };
        contacts.push(c);
        return changeContact(c, body as ContactChange);
      }
      case "GET /contacts/#": return contacts.find((c) => c.id === id);
      case "GET /contacts/#/messages": return contacts.some((c) => c.id === id) ? messagesWith(contacts.find((c) => c.id === id)!) : undefined;
      case "PUT /contacts/#": {
        const c = contacts.find((x) => x.id === id);
        const change = body as ContactChange;
        if (!c || change.etag !== c.etag) {
          return conflict(c ?? null);
        }
        if (change.addressBookId && change.addressBookId !== c.addressBookId) {
          c.id += 500; // there it is another one
        }
        return changeContact(c, change);
      }
      case "DELETE /contacts/#": {
        const at = contacts.findIndex((c) => c.id === id);
        if (at < 0 || (body as ContactRemoval).etag !== contacts[at].etag) {
          return conflict(contacts[at] ?? null);
        }
        [removedContact] = contacts.splice(at, 1);
        publish("contacts.changed", {});
        return { undo: "1" } satisfies RemovedContact;
      }
      case "POST /contacts/undo":
        contacts.push(removedContact!);
        return changeContact(removedContact!, {});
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
      loggedOut = true;
      if (!silently) {
        publish("session.ended", {});
      }
    },
    refreshes: () => refreshes,
    /** How many pages are connected for live updates. */
    connected: () => streams.size,
    people,
    shares,
    received: () => received,
    /** Something changes with what others share. */
    share(now: ReceivedShare[]) {
      received = now;
      publish("shares.changed", {});
    },
    /** Makes a link as an administrator does elsewhere, and returns its token. An earlier one is over. */
    invite: (name: string) => inviteUser(people.find((u) => u.name === name)!.id).link.split("#")[1],
    addresses,
    /** Something that waits to be sent, and needs the user. */
    fillOutbox() {
      outbox = [{ id: 1, accountId: 1, ...more.waiting, state: "failed", attempts: 3, nextAttemptAt: "", createdAt: new Date(now - hour).toISOString(), editable: true, scheduledAt: "", senderId: 10 }];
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
      if (/^\/contacts\/\d+\/photo$/.test(path)) {
        res.writeHead(302, { Location: "/icon-192.png" }).end();
        return true;
      }
      if (path === "/events") {
        res.writeHead(200, { "Content-Type": "text/event-stream", "Cache-Control": "no-store" });
        res.write(": connected\n\n");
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
