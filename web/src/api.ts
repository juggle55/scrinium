// Thin typed wrappers around the Go API. Keep response types in sync with
// internal/server (later: generate them from an OpenAPI spec).

export type Status = {
  version: string;
  schemaVersion: number;
  accounts: number;
};

async function getJSON<T>(path: string): Promise<T> {
  const res = await fetch(path, { headers: { Accept: "application/json" } });
  if (!res.ok) {
    throw new Error(`${path} answered ${res.status}`);
  }
  return res.json() as Promise<T>;
}

export const api = {
  status: () => getJSON<Status>("/api/v1/status"),
};
