// Thin typed wrappers around the Go API. Keep response types in sync with
// internal/server (later: generate them from an OpenAPI spec).

export type Status = {
  version: string;
  schemaVersion: number;
  accounts: number;
  hasSecretKey: boolean;
  /** Limit for all attachments of a message together. */
  maxUploadBytes: number;
};

export type Security = "tls" | "starttls" | "none";

export type AccountSettings = {
  displayName: string;
  email: string;
  /** #rrggbb */
  color: string;
  imapHost: string;
  imapPort: number;
  imapSecurity: Security;
  smtpHost: string;
  smtpPort: number;
  smtpSecurity: Security;
  username: string;
  /** False pauses syncing. */
  enabled: boolean;
  /** Store sent mail in the Sent folder. Off if the provider does that. */
  saveSent: boolean;
};

export type Account = AccountSettings & {
  id: number;
  /** False if no password is stored that the server can decrypt. */
  hasPassword: boolean;
  /** xoauth2: signed in at a provider, whose servers are fixed. */
  authMethod: "password" | "xoauth2";
  /** Id of the OAuth provider, only with xoauth2. */
  provider?: string;
  /** The provider's permission has ended, or can't be read. */
  needsSignIn: boolean;
};

/** A mail provider that Scrinium is set up to sign in with. */
export type Provider = { id: string; name: string };

export type SignInStart =
  | { accountId: number }
  | { email: string; displayName: string; color: string };

/** How the last sign-in ended. */
export type SignInResult = { accountId?: number; error?: string };

export type ConnectionResult = { ok: boolean; error?: string };

export type AccountStatus = {
  accountId: number;
  state: "syncing" | "idle" | "retrying" | "stopped" | "paused";
  /** ISO time, empty if never. */
  lastSuccess: string;
  /** Empty while everything works. */
  lastError: string;
};

export type Mailbox = {
  id: number;
  accountId: number;
  /** Full path, with parent folders separated by delimiter. */
  name: string;
  delimiter: string;
  /** Empty for ordinary folders. */
  role: "" | "inbox" | "sent" | "drafts" | "trash" | "junk" | "archive";
  unread: number;
};

export type Message = {
  id: number;
  mailboxId: number;
  accountId: number;
  subject: string;
  fromName: string;
  fromAddr: string;
  /** ISO time. */
  receivedAt: string;
  seen: boolean;
  flagged: boolean;
  hasAttachments: boolean;
};

/** Newest first; nextCursor is empty on the last page. */
export type MessagePage = { messages: Message[]; nextCursor: string };

export type SearchRequest = {
  query: string;
  /** Without it, all folders except trash and junk are searched. */
  mailboxId?: number;
  /** Where days begin at midnight, like "Europe/Berlin". */
  timeZone: string;
  before: string;
  limit: number;
  /** Up to 2000 messages that are in the results even if they do not match. */
  keep: number[];
};

/** One line of the answer. Lines without content only keep the connection open. */
export type TextSearchLine = {
  /** First line: the accounts that are searched. */
  accounts?: number[];
  accountId?: number;
  /** Messages found, to be passed to search as keep. */
  ids?: number[];
  /** The account is finished. error and incomplete come with it. */
  done?: boolean;
  error?: string;
  /** The server found messages that are not loaded yet. */
  incomplete?: boolean;
  /** Last line, if the search ended early. */
  stopped?: "replaced" | "limit";
};

export type Action = "seen" | "unseen" | "flag" | "unflag" | "move" | "archive" | "trash" | "delete";

export type ActionResult = {
  id: number;
  ok: boolean;
  error?: string;
  /** Errors the user can do something about. */
  code?: "noArchive" | "othersDeleted";
  /** Move the message to this folder to undo the action. */
  movedFrom?: number;
};

/** The login to the calendar server. */
export type DAVAccount = {
  /** False if the administrator has not set up a server. */
  configured: boolean;
  /** Empty without a login. */
  username: string;
  /** The stored password can't be read. */
  needsPassword: boolean;
};

export type Calendar = {
  id: number;
  name: string;
  /** #rrggbb or #rrggbbaa, empty if the server has none. */
  color: string;
  readOnly: boolean;
  /** The user does not want to see its events. */
  hidden: boolean;
  /** How many events Scrinium cannot read and does not show. */
  unreadable: number;
};

export type CalendarStatus = {
  /** syncing: the first time. stopped: waits for a new login. */
  state: "syncing" | "idle" | "retrying" | "stopped";
  /** Empty if never since Scrinium started. */
  lastSuccess: string;
  /** Empty while everything works. */
  lastError: string;
};

export type CalendarEvent = {
  eventId: number;
  calendarId: number;
  /** Names the occurrence of a series. */
  key: string;
  /** Times in UTC, or days like 2026-01-31 if allDay. The end is not included. */
  start: string;
  end: string;
  allDay: boolean;
  title: string;
  location: string;
  repeats: boolean;
  cancelled: boolean;
  /** Scrinium does not calculate the other occurrences of this series. */
  incomplete: boolean;
};

export type Attendee = {
  name: string;
  addr: string;
  /** Lower case, such as accepted, declined, tentative or needs-action. */
  status: string;
  optional: boolean;
};

export type CalendarEventDetails = CalendarEvent & {
  description: string;
  /** Only http and https. */
  url: string;
  /** Empty for whole days and local times. */
  timeZone: string;
  /** The RRULE, empty if the event does not repeat. */
  recurrence: string;
  organizer: Attendee | null;
  attendees: Attendee[];
  /** secondsBefore the start, or a time in at. */
  reminders: { secondsBefore: number; at: string }[];
};

export type Address = { name: string; addr: string };

export type Attachment = {
  id: string;
  name: string;
  /** As claimed by the sender. */
  type: string;
  /** Bytes. */
  size: number;
};

export type MessageDetail = {
  id: number;
  mailboxId: number;
  accountId: number;
  subject: string;
  from: Address[];
  to: Address[];
  cc: Address[];
  /** ISO time. */
  date: string;
  text: string;
  /**
   * Sanitized, empty if there is none. Images have the address "part:ID",
   * "remote:N" or "missing:image" and must be filled in. Only show it inside
   * a sandboxed frame.
   */
  html: string;
  /** How many remote images there are. */
  remoteImages: number;
  attachments: Attachment[];
  incomplete: boolean;
};

/** Addresses are kept as typed. */
export type DraftContent = {
  /** 0 if the account was deleted. */
  accountId: number;
  to: string;
  cc: string;
  bcc: string;
  subject: string;
  text: string;
};

export type Upload = { id: number; name: string; type: string; size: number };

export type Draft = DraftContent & {
  id: number;
  attachments: Upload[];
  /** ISO time. */
  updatedAt: string;
};

export type DraftSummary = { id: number; accountId: number; to: string; subject: string; updatedAt: string };

export type NewDraft =
  | { mode: "new"; accountId: number }
  | { mode: "reply" | "replyAll" | "forward"; messageId: number };

export type OutboxItem = {
  id: number;
  accountId: number;
  /** All recipients, with blind copies. */
  to: string;
  subject: string;
  /**
   * unclear: the connection broke while handing over, so it may have been
   * sent. sent: only the copy in the Sent folder is missing.
   */
  state: "queued" | "sending" | "unclear" | "failed" | "sent";
  /** What went wrong the last time, or empty. */
  error: string;
  attempts: number;
  /** ISO times. */
  nextAttemptAt: string;
  createdAt: string;
};

export type Preferences = { markSeenOnOpen: boolean };

export type User = {
  id: number;
  name: string;
};

export class ApiError extends Error {
  constructor(
    readonly status: number,
    message: string,
    /** Seconds to wait, only set on 429. */
    readonly retryAfterSeconds?: number,
  ) {
    super(message);
  }
}

export function isBadRequest(err: unknown): boolean {
  return err instanceof ApiError && err.status === 400;
}

export function isNotFound(err: unknown): boolean {
  return err instanceof ApiError && err.status === 404;
}

export function isUnauthorized(err: unknown): boolean {
  return err instanceof ApiError && err.status === 401;
}

async function check(res: Response, path: string): Promise<Response> {
  if (!res.ok) {
    // Errors are {"error": "..."}, unless a proxy answered instead of us.
    const detail = await res.json().catch(() => null);
    throw new ApiError(
      res.status,
      detail?.error ?? `${path} answered ${res.status}`,
      detail?.retryAfterSeconds,
    );
  }
  return res;
}

async function request<T>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const headers: Record<string, string> = { Accept: "application/json" };
  if (body !== undefined) {
    headers["Content-Type"] = "application/json";
  }
  const res = await fetch(path, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
    signal,
  });
  await check(res, path);
  return (res.status === 204 ? undefined : await res.json()) as T;
}

export const api = {
  status: () => request<Status>("GET", "/api/v1/status"),
  /** The logged-in user, or null. */
  me: () =>
    request<User>("GET", "/api/v1/auth/me").catch((err: unknown) => {
      if (isUnauthorized(err)) {
        return null;
      }
      throw err;
    }),
  login: (name: string, password: string) =>
    request<User>("POST", "/api/v1/auth/login", { name, password }),
  logout: () => request<void>("POST", "/api/v1/auth/logout"),

  accounts: () => request<Account[]>("GET", "/api/v1/accounts"),
  createAccount: (body: AccountSettings & { password?: string }) =>
    request<Account>("POST", "/api/v1/accounts", body),
  updateAccount: (id: number, body: Partial<AccountSettings> & { password?: string }) =>
    request<Account>("PATCH", `/api/v1/accounts/${id}`, body),
  deleteAccount: (id: number) => request<void>("DELETE", `/api/v1/accounts/${id}`),
  /** Without a password, the stored one of accountId is used. */
  providers: () => request<Provider[]>("GET", "/api/v1/oauth/providers"),
  /** Returns the provider's page, where the browser has to go. */
  startSignIn: (provider: string, body: SignInStart) =>
    request<{ url: string }>("POST", `/api/v1/oauth/${provider}/start`, body),
  /** Can be read once, null if there is none. */
  signInResult: () => request<SignInResult | null>("GET", "/api/v1/oauth/result"),
  testAccount: (body: AccountSettings & { password?: string; accountId?: number }) =>
    request<{ imap: ConnectionResult; smtp: ConnectionResult }>("POST", "/api/v1/accounts/test", body),
  accountStatus: (id: number) => request<AccountStatus>("GET", `/api/v1/accounts/${id}/status`),

  mailboxes: () => request<Mailbox[]>("GET", "/api/v1/mailboxes"),
  messages: (mailbox: number, before: string) =>
    request<MessagePage>("GET", `/api/v1/messages?mailbox=${mailbox}&limit=100&before=${before}`),
  message: (id: number) => request<MessageDetail>("GET", `/api/v1/messages/${id}`),
  /** Marks it as read, unless that is switched off. */
  messageOpened: (id: number) => request<void>("POST", `/api/v1/messages/${id}/opened`),
  partUrl: (id: number, part: string) => `/api/v1/messages/${id}/parts/${part}`,
  blob: async (path: string) => (await check(await fetch(path), path)).blob(),
  /** Up to 1000 messages. allowExpunge confirms "othersDeleted". */
  act: (body: { ids: number[]; action: Action; mailboxId?: number; allowExpunge?: boolean }) =>
    request<{ results: ActionResult[] }>("POST", "/api/v1/messages/actions", body).then((r) => r.results),
  /** Without a folder, a new one is created. */
  setArchive: (accountId: number, mailboxId?: number) =>
    request<void>("PUT", `/api/v1/accounts/${accountId}/archive`, { mailboxId }),
  unifiedInbox: (before: string) =>
    request<MessagePage>("GET", `/api/v1/unified-inbox?limit=100&before=${before}`),
  /** Status 400 means that the query is wrong and why. */
  search: (body: SearchRequest, signal: AbortSignal) => request<MessagePage>("POST", "/api/v1/search", body, signal),
  /** Lets the mail servers search the texts. Calls onLine for each result until the search ends. */
  searchTexts: async (
    body: Pick<SearchRequest, "query" | "mailboxId" | "timeZone">,
    signal: AbortSignal,
    onLine: (line: TextSearchLine) => void,
  ) => {
    const path = "/api/v1/search/texts";
    const headers = { "Content-Type": "application/json" };
    const res = await check(await fetch(path, { method: "POST", headers, body: JSON.stringify(body), signal }), path);
    const reader = res.body!.pipeThrough(new TextDecoderStream()).getReader();
    let rest = "";
    for (;;) {
      const { done, value } = await reader.read();
      if (done) {
        return;
      }
      const lines = (rest + value).split("\n");
      rest = lines.pop()!;
      lines.forEach((line) => onLine(JSON.parse(line)));
    }
  },

  drafts: () => request<DraftSummary[]>("GET", "/api/v1/drafts"),
  draft: (id: number) => request<Draft>("GET", `/api/v1/drafts/${id}`),
  createDraft: (body: NewDraft) => request<Draft>("POST", "/api/v1/drafts", body),
  updateDraft: (id: number, body: DraftContent) => request<void>("PUT", `/api/v1/drafts/${id}`, body),
  deleteDraft: (id: number) => request<void>("DELETE", `/api/v1/drafts/${id}`),
  upload: async (draftId: number, file: File): Promise<Upload> => {
    const form = new FormData();
    form.append("draftId", String(draftId)); // the server expects it first
    form.append("file", file);
    const path = "/api/v1/uploads";
    return (await check(await fetch(path, { method: "POST", body: form }), path)).json();
  },
  deleteUpload: (id: number) => request<void>("DELETE", `/api/v1/uploads/${id}`),
  /** Moves the draft to the outbox. */
  send: (draftId: number) => request<{ outboxId: number }>("POST", "/api/v1/messages/send", { draftId }),
  outbox: () => request<OutboxItem[]>("GET", "/api/v1/outbox"),
  retryOutbox: (id: number) => request<void>("POST", `/api/v1/outbox/${id}/retry`),
  /** Turns the message into a draft again. */
  editOutbox: (id: number) => request<{ draftId: number }>("POST", `/api/v1/outbox/${id}/edit`),
  discardOutbox: (id: number) => request<void>("DELETE", `/api/v1/outbox/${id}`),
  suggestAddresses: (query: string) =>
    request<Address[]>("GET", `/api/v1/addresses?q=${encodeURIComponent(query)}`),

  davAccount: () => request<DAVAccount>("GET", "/api/v1/dav/account"),
  /** Logs in first, and stores nothing if that fails. */
  saveDAVAccount: (body: { username: string; password: string }) =>
    request<DAVAccount>("PUT", "/api/v1/dav/account", body),
  deleteDAVAccount: () => request<void>("DELETE", "/api/v1/dav/account"),
  /** As they were loaded last. */
  calendars: () =>
    request<{ calendars: Calendar[]; status: CalendarStatus | null }>("GET", "/api/v1/calendars"),
  hideCalendar: (id: number, hidden: boolean) => request<void>("PATCH", `/api/v1/calendars/${id}`, { hidden }),
  /** Starts a sync and does not wait for it. */
  refreshCalendars: () => request<void>("POST", "/api/v1/calendars/refresh"),
  /** from and to are RFC 3339 times, timeZone a name like Europe/Berlin. */
  calendarEvents: (from: string, to: string, timeZone: string) =>
    request<{ events: CalendarEvent[]; truncated: boolean }>(
      "GET",
      `/api/v1/calendar/events?${new URLSearchParams({ from, to, timeZone })}`,
    ),
  calendarEvent: (id: number, key: string, timeZone: string) =>
    request<CalendarEventDetails>("GET", `/api/v1/calendar/events/${id}?${new URLSearchParams({ key, timeZone })}`),

  preferences: () => request<Preferences>("GET", "/api/v1/preferences"),
  updatePreferences: (body: Partial<Preferences>) => request<Preferences>("PATCH", "/api/v1/preferences", body),
};
