import type { InvalidateQueryFilters, QueryClient } from "@tanstack/react-query";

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
