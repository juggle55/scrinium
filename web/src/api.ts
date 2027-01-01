// How the browser talks to the server. The functions for its routes are generated,
// see apiClient.ts.

import type { AccountIcon, ContactRefusal, ErrorResponse, EventRefusal } from "./apiTypes.ts";
import { say, t } from "./i18n/index.ts";
import { page } from "./missed.ts";

export * as api from "./apiClient.ts";
export type * from "./apiTypes.ts";

// Go cannot express that some fields belong together. These say so, and the
// compiler checks them against the types of the server where they are used.

export type SignInStart =
  | { accountId: number }
  | { email: string; name: string; color: string; icon: AccountIcon; newPicture?: string; readOnly: boolean };

export type NewDraft =
  /** From the default address of the account, unless it is from another one. */
  | { mode: "new"; accountId: number; senderId?: number }
  /** The last one goes on with a message in a folder for drafts. */
  | { mode: "reply" | "replyAll" | "forward" | "continue"; messageId: number };

export class ApiError extends Error {
  readonly status: number;
  /** Seconds to wait, only set on 429. */
  readonly retryAfterSeconds?: number;
  /** What the server says, for when that decides what happens next. */
  readonly code?: string;
  /** What is in that sentence, such as the name of a server. */
  readonly values?: Record<string, string>;
  /** Only set if the user has to decide what happens to an event or a contact. */
  readonly refusal?: EventRefusal | ContactRefusal;

  constructor(status: number, message: string, { code, values, retryAfterSeconds, refusal }: Pick<ApiError, "code" | "values" | "retryAfterSeconds" | "refusal"> = {}) {
    super(message);
    this.status = status;
    this.code = code;
    this.values = values;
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
export function needsConfirmation(err: unknown): boolean {
  return err instanceof ApiError && err.code === "confirmFirst";
}

export function isUnauthorized(err: unknown): boolean {
  return err instanceof ApiError && err.status === 401;
}

/** Browsers explain a missing connection in their own way, usually in English. */
async function load(path: string, init?: RequestInit): Promise<Response> {
  try {
    const answer = await fetch(path, init);
    page.answered(answer.headers.get("Scrinium-State"));
    return answer;
  } catch (err) {
    const cancelled = init?.signal?.aborted && (err as Error).name !== "TimeoutError";
    throw cancelled ? err : new Error(t.noServer);
  }
}

async function check(res: Response, path: string): Promise<Response> {
  if (!res.ok) {
    // Unless a proxy answered instead of us.
    const detail: (ErrorResponse & Partial<EventRefusal>) | null = await res.json().catch(() => null);
    const said = Array.isArray(detail?.error) ? detail.error : undefined;
    throw new ApiError(res.status, said ? say(said) : t.badAnswer({ path, status: String(res.status) }), {
      code: said?.[0]?.code,
      values: said?.[0]?.values,
      retryAfterSeconds: detail?.retryAfterSeconds,
      refusal: detail?.reason && (detail as EventRefusal),
    });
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

/** Sends a file and says how far it is, from 0 to 1. fetch cannot do that. */
export function sendFile<T>(path: string, form: FormData, onProgress: (share: number) => void, signal: AbortSignal): Promise<T> {
  return new Promise((resolve, reject) => {
    const call = new XMLHttpRequest();
    call.open("POST", path);
    call.upload.onprogress = (e) => e.lengthComputable && onProgress(e.loaded / e.total);
    call.onload = () =>
      check(new Response(call.responseText, { status: call.status }), path)
        .then((res) => res.json() as Promise<T>)
        .then(resolve, reject);
    call.onerror = () => reject(new Error(t.noServer));
    call.onabort = () => reject(signal.reason as Error);
    signal.addEventListener("abort", () => call.abort());
    call.send(form);
  });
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

/** T is the answer. Only apiClient.ts knows what fits a route. */
export async function request<T>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const headers: Record<string, string> = { Accept: "application/json" };
  if (body !== undefined) {
    headers["Content-Type"] = "application/json";
  }
  const text = body === undefined ? undefined : JSON.stringify(body);
  const res = await load(path, {
    method,
    headers,
    body: text,
    signal,
    // It arrives even if the page is closed right now. Browsers do that for up to 64 KiB.
    keepalive: method === "PUT" && !!text && new Blob([text]).size < 60_000,
  });
  await check(res, path);
  return (res.status === 204 ? undefined : await res.json()) as T;
}
