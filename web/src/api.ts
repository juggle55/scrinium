// How the browser talks to the server. The functions for its routes are generated,
// see apiClient.ts.

import type {
  Account, AccountNotify, AccountSettings, AccountStatus, AccountTest, AccountTestResult,
  AddressBookChange, AddressBookRemoval, AddressBooks, AuthServer, Confirmation, ConfirmedServer,
  Contact, ContactChange, ContactDetails, ContactRefusal, ContactRemoval, CurrentImport,
  ErrorResponse, EventRefusal, ImageSender, Import, ImportPreview, ImportPreviewRequest, ImportStart,
  ImportTarget, LoginEntry, LoginRequest, NewAccount, NewAddressBook, NewContact, NewDevice,
  NewPasskey, NewPasskeyRequest, NewSender, NotificationSettings, PasskeyAssertion, PasskeyLogin,
  PasskeyName, PasskeyRequest, PasskeySettings, Preferences, Provider, RemovedContact, SavedContact,
  Sender, SenderChange, SignInRequest, SignInResponse, SignInResult, User,
} from "./apiTypes.ts";
import * as client from "./apiClient.ts";
import { say, t } from "./i18n/index.ts";

export type * from "./apiTypes.ts";

// Go cannot express that some fields belong together. These say so, and the
// calls below check them against the types of the server.

export type SignInStart =
  | { accountId: number }
  | { email: string; displayName: string; color: string };

export type NewDraft =
  | { mode: "new"; accountId: number }
  /** The last one goes on with a message in a folder for drafts. */
  | { mode: "reply" | "replyAll" | "forward" | "continue"; messageId: number };

export class ApiError extends Error {
  readonly status: number;
  /** Seconds to wait, only set on 429. */
  readonly retryAfterSeconds?: number;
  /** Only set if the user has to decide what happens to an event or a contact. */
  readonly refusal?: EventRefusal | ContactRefusal;

  constructor(status: number, message: string, retryAfterSeconds?: number, refusal?: EventRefusal | ContactRefusal) {
    super(message);
    this.status = status;
    this.retryAfterSeconds = retryAfterSeconds;
    this.refusal = refusal;
  }
}

export function isBadRequest(err: unknown): boolean {
  return err instanceof ApiError && err.status === 400;
}

export function isNotFound(err: unknown): boolean {
  return err instanceof ApiError && err.status === 404;
}

/** The user has to confirm first who they are. */
export function isForbidden(err: unknown): boolean {
  return err instanceof ApiError && err.status === 403;
}

export function isUnauthorized(err: unknown): boolean {
  return err instanceof ApiError && err.status === 401;
}

/** Browsers explain a missing connection in their own way, usually in English. */
async function load(path: string, init?: RequestInit): Promise<Response> {
  try {
    return await fetch(path, init);
  } catch (err) {
    throw init?.signal?.aborted ? err : new Error(t.noServer);
  }
}

async function check(res: Response, path: string): Promise<Response> {
  if (!res.ok) {
    // Unless a proxy answered instead of us.
    const detail: (ErrorResponse & Partial<EventRefusal>) | null = await res.json().catch(() => null);
    throw new ApiError(
      res.status,
      Array.isArray(detail?.error) ? say(detail.error) : t.badAnswer({ path, status: String(res.status) }),
      detail?.retryAfterSeconds,
      detail?.reason && (detail as EventRefusal),
    );
  }
  return res;
}

/** The address of a route with parameters, but for those that are left out. */
export function withQuery(path: string, query: Record<string, string | number | boolean | undefined>): string {
  const given = Object.entries(query).filter(([, value]) => value !== undefined && value !== false);
  const text = new URLSearchParams(given.map(([name, value]) => [name, value === true ? "1" : String(value)])).toString();
  return text ? `${path}?${text}` : path;
}

/** An image, for example. */
export async function loadBlob(path: string): Promise<Blob> {
  return (await check(await load(path), path)).blob();
}

/** Sends files. T is the answer. */
export async function requestForm<T>(path: string, form: FormData): Promise<T> {
  return (await check(await load(path, { method: "POST", body: form }), path)).json();
}

/** For an answer with one JSON object per line. Calls onLine for each, as it comes. */
export async function requestLines<T>(path: string, body: unknown, signal: AbortSignal, onLine: (line: T) => void): Promise<void> {
  const headers = { "Content-Type": "application/json" };
  const res = await check(await load(path, { method: "POST", headers, body: JSON.stringify(body), signal }), path);
  const reader = res.body!.pipeThrough(new TextDecoderStream()).getReader();
  let rest = "";
  for (;;) {
    const { done, value } = await reader.read();
    if (done) {
      return;
    }
    const lines = (rest + value).split("\n");
    rest = lines.pop()!;
    lines.forEach((line) => onLine(JSON.parse(line) as T));
  }
}

/** T is the answer, B the body. */
export async function request<T, B = unknown>(method: string, path: string, body?: B, signal?: AbortSignal): Promise<T> {
  const headers: Record<string, string> = { Accept: "application/json" };
  if (body !== undefined) {
    headers["Content-Type"] = "application/json";
  }
  const res = await load(path, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
    signal,
  });
  await check(res, path);
  return (res.status === 204 ? undefined : await res.json()) as T;
}

export const api = {
  ...client,
  /** The logged-in user, or null. */
  me: () =>
    request<User>("GET", "/api/v1/auth/me").catch((err: unknown) => {
      if (isUnauthorized(err)) {
        return null;
      }
      throw err;
    }),
  login: (name: string, password: string) =>
    request<User, LoginRequest>("POST", "/api/v1/auth/login", { name, password }),
  logout: () => request<void>("POST", "/api/v1/auth/logout"),
  askPasskey: () => request<PasskeyRequest>("POST", "/api/v1/auth/passkey/options"),
  loginPasskey: (body: PasskeyAssertion) => request<PasskeyLogin, PasskeyAssertion>("POST", "/api/v1/auth/passkey", body),
  /** With a password or a passkey. It counts for five minutes. */
  confirm: (body: Confirmation) => request<void, Confirmation>("POST", "/api/v1/auth/confirm", body),
  askConfirmation: () => request<PasskeyRequest>("POST", "/api/v1/auth/confirm/options"),
  passkeys: () => request<PasskeySettings>("GET", "/api/v1/auth/passkeys"),
  // Status 403 asks for a confirmation.
  askNewPasskey: () => request<NewPasskeyRequest>("POST", "/api/v1/auth/passkeys/options"),
  addPasskey: (body: NewPasskey) => request<void, NewPasskey>("POST", "/api/v1/auth/passkeys", body),
  deletePasskey: (id: number) => request<void>("DELETE", `/api/v1/auth/passkeys/${id}`),
  renamePasskey: (id: number, name: string) => request<void, PasskeyName>("PATCH", `/api/v1/auth/passkeys/${id}`, { name }),
  logins: () => request<LoginEntry[]>("GET", "/api/v1/auth/sessions"),
  endLogin: (id: number) => request<void>("DELETE", `/api/v1/auth/sessions/${id}`),
  endOtherLogins: () => request<void>("DELETE", "/api/v1/auth/sessions"),

  accounts: () => request<Account[]>("GET", "/api/v1/accounts"),
  createAccount: (body: AccountSettings & { password?: string }) =>
    request<Account, Partial<NewAccount>>("POST", "/api/v1/accounts", body),
  updateAccount: (id: number, body: Partial<AccountSettings> & { password?: string }) =>
    request<Account, Partial<NewAccount>>("PATCH", `/api/v1/accounts/${id}`, body),
  deleteAccount: (id: number) => request<void>("DELETE", `/api/v1/accounts/${id}`),
  /** How the mail server signs its checks of senders, from the newest messages. */
  findAuthServer: (accountId: number) => request<AuthServer>("GET", `/api/v1/accounts/${accountId}/auth-server`),
  setAuthServer: (accountId: number, server: string) =>
    request<void, ConfirmedServer>("PUT", `/api/v1/accounts/${accountId}/auth-server`, { server }),
  imageSenders: () => request<string[]>("GET", "/api/v1/image-senders"),
  addImageSender: (address: string) => request<void, ImageSender>("POST", "/api/v1/image-senders", { address }),
  removeImageSender: (address: string) => request<void, ImageSender>("DELETE", "/api/v1/image-senders", { address }),
  addSender: (accountId: number, body: NewSender) =>
    request<Sender, NewSender>("POST", `/api/v1/accounts/${accountId}/senders`, body),
  updateSender: (accountId: number, id: number, body: SenderChange) =>
    request<Sender, SenderChange>("PATCH", `/api/v1/accounts/${accountId}/senders/${id}`, body),
  deleteSender: (accountId: number, id: number) => request<void>("DELETE", `/api/v1/accounts/${accountId}/senders/${id}`),
  providers: () => request<Provider[]>("GET", "/api/v1/oauth/providers"),
  /** Returns the provider's page, where the browser has to go. */
  startSignIn: (provider: string, body: SignInStart) =>
    request<SignInResponse, SignInRequest>("POST", `/api/v1/oauth/${provider}/start`, body),
  /** Can be read once, null if there is none. */
  signInResult: () => request<SignInResult | null>("GET", "/api/v1/oauth/result"),
  /** Without a password, the stored one of accountId is used. */
  testAccount: (body: AccountTest) => request<AccountTestResult, AccountTest>("POST", "/api/v1/accounts/test", body),
  accountStatus: (id: number) => request<AccountStatus>("GET", `/api/v1/accounts/${id}/status`),

  /** As they were loaded last. */
  addressBooks: () => request<AddressBooks>("GET", "/api/v1/address-books"),
  /** Starts a sync and does not wait for it. */
  refreshAddressBooks: () => request<void>("POST", "/api/v1/address-books/refresh"),

  createAddressBook: (name: string) => request<void, NewAddressBook>("POST", "/api/v1/address-books", { name }),
  /** Hiding only concerns Scrinium, the name is changed on the server. */
  updateAddressBook: (id: number, body: Partial<AddressBookChange>) =>
    request<void, Partial<AddressBookChange>>("PATCH", `/api/v1/address-books/${id}`, body),
  deleteAddressBook: (id: number, name: string) => request<void, AddressBookRemoval>("DELETE", `/api/v1/address-books/${id}`, { name }),

  /** All of them, also those in hidden address books. */
  contacts: () => request<Contact[]>("GET", "/api/v1/contacts"),
  contact: (id: number) => request<ContactDetails>("GET", `/api/v1/contacts/${id}`),
  photoUrl: (id: number) => `/api/v1/contacts/${id}/photo`,
  // Left out fields stay as they are.
  createContact: (body: Partial<NewContact>) => request<SavedContact, Partial<NewContact>>("POST", "/api/v1/contacts", body),
  updateContact: (id: number, body: Partial<ContactChange>) =>
    request<SavedContact, Partial<ContactChange>>("PUT", `/api/v1/contacts/${id}`, body),
  deleteContact: (id: number, etag: string) => request<RemovedContact, ContactRemoval>("DELETE", `/api/v1/contacts/${id}`, { etag }),
  undoDeleteContact: (undo: string) => request<SavedContact, RemovedContact>("POST", "/api/v1/contacts/undo", { undo }),

  // Downloads, which the server writes while they are sent.
  exportUrl: "/api/v1/export",
  exportCalendarUrl: (id: number) => `/api/v1/calendars/${id}/export`,
  exportAddressBookUrl: (id: number) => `/api/v1/address-books/${id}/export`,
  /** The last import, for an hour. */
  currentImport: () => request<CurrentImport>("GET", "/api/v1/import"),
  /** Takes files apart. Nothing is stored before startImport. */
  readImport: async (files: File[]): Promise<Import> => {
    const form = new FormData();
    files.forEach((file) => form.append("file", file));
    const path = "/api/v1/import";
    return (await check(await load(path, { method: "POST", body: form }), path)).json();
  },
  previewImport: (id: string, targets: ImportTarget[]) =>
    request<ImportPreview[], ImportPreviewRequest>("POST", `/api/v1/import/${id}/preview`, { targets }),
  startImport: (id: string, body: ImportStart) => request<Import, ImportStart>("POST", `/api/v1/import/${id}/start`, body),
  undoImport: (id: string) => request<Import>("POST", `/api/v1/import/${id}/undo`),
  /** Stops an import, or forgets one that does not run. */
  stopImport: (id: string) => request<void>("DELETE", `/api/v1/import/${id}`),

  notifications: () => request<NotificationSettings>("GET", "/api/v1/notifications"),
  /** Turns them on for this browser. */
  registerDevice: (body: NewDevice) => request<void, NewDevice>("PUT", "/api/v1/notifications/device", body),
  testNotification: () => request<void>("POST", "/api/v1/notifications/test"),
  removeDevice: (id: number) => request<void>("DELETE", `/api/v1/notifications/devices/${id}`),
  setAccountNotify: (id: number, notify: boolean) =>
    request<void, AccountNotify>("PUT", `/api/v1/notifications/accounts/${id}`, { notify }),

  preferences: () => request<Preferences>("GET", "/api/v1/preferences"),
  updatePreferences: (body: Partial<Preferences>) => request<Preferences, Partial<Preferences>>("PATCH", "/api/v1/preferences", body),
};
