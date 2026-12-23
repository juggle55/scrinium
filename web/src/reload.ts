import type { InvalidateQueryFilters, QueryClient } from "@tanstack/react-query";

/**
 * Loads queries again because their data has changed on the server.
 * invalidateQueries alone is not enough while a query loads for the first time:
 * it waits for that request, whose answer may be from before the change.
 */
export async function reloadQueries(client: QueryClient, filters: InvalidateQueryFilters): Promise<void> {
  const loading = client.getQueryCache().findAll(filters)
    .some(({ state }) => state.fetchStatus !== "idle" && state.data === undefined);
  await client.invalidateQueries(filters);
  if (loading) {
    await client.invalidateQueries(filters);
  }
}
