// Thin typed wrappers around the Go API. Keep response types in sync with
// internal/server (later: generate them from an OpenAPI spec).

export type Status = {
  version: string;
  schemaVersion: number;
  accounts: number;
};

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

export function isUnauthorized(err: unknown): boolean {
  return err instanceof ApiError && err.status === 401;
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = { Accept: "application/json" };
  if (body !== undefined) {
    headers["Content-Type"] = "application/json";
  }
  const res = await fetch(path, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (!res.ok) {
    // Errors are {"error": "..."}, unless a proxy answered instead of us.
    const detail = await res.json().catch(() => null);
    throw new ApiError(
      res.status,
      detail?.error ?? `${path} answered ${res.status}`,
      detail?.retryAfterSeconds,
    );
  }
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
};
