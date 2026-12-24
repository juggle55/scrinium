// How the browser talks to the server. The functions for its routes are generated,
// see apiClient.ts.

import type {
  Confirmation, ContactRefusal, ErrorResponse, EventRefusal, LoginEntry, LoginRequest, NewPasskey,
  NewPasskeyRequest, PasskeyAssertion, PasskeyLogin, PasskeyName, PasskeyRequest, PasskeySettings,
  User,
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

};
