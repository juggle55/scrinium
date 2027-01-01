import type { InvalidateQueryFilters, QueryClient, QueryKey } from "@tanstack/react-query";

/** What is on its way to the server, by the key of what it changes. See updateNow in queries.ts. */
export const saving = new Map<string, Promise<unknown>>();

/**
 * Loads queries again because their data has changed on the server.
 * invalidateQueries alone is not enough while a query loads for the first time:
 * it waits for that request, whose answer may be from before the change.
 * What is being saved is left out: the answer could be from before that, and it is loaded again right after it.
 */
export async function reloadQueries(client: QueryClient, which: InvalidateQueryFilters): Promise<void> {
  const filters: InvalidateQueryFilters = { ...which, predicate: (query) => !saving.has(JSON.stringify(query.queryKey)) && (which.predicate?.(query) ?? true) };
  const loading = client.getQueryCache().findAll(filters)
    .some(({ state }) => state.fetchStatus !== "idle" && state.data === undefined);
  await client.invalidateQueries(filters);
  if (loading) {
    await client.invalidateQueries(filters);
  }
}

/** In milliseconds. Events often come several at a time, such as one for each account after a sync. */
const gathering = 50;
/** And not more often than that. */
const between = 500;

/** Collects what is to be loaded again, so that many events at once load everything only once. */
export function collector(client: QueryClient) {
  const waiting = new Map<unknown, () => unknown>();
  let timer: ReturnType<typeof setTimeout> | undefined;
  let last = -between;
  return {
    /** Keys of queries, or functions that are the same every time. */
    soon(...what: (QueryKey | (() => unknown))[]) {
      for (const one of what) {
        if (typeof one === "function") {
          waiting.set(one, one);
        } else {
          waiting.set(JSON.stringify(one), () => reloadQueries(client, { queryKey: one }));
        }
      }
      timer ??= setTimeout(() => {
        timer = undefined;
        last = performance.now();
        const now = [...waiting.values()];
        waiting.clear();
        now.forEach((load) => void load());
      }, Math.max(gathering, last + between - performance.now()));
    },
    end() {
      clearTimeout(timer);
      timer = undefined;
      waiting.clear();
    },
  };
}
