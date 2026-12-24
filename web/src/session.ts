import { MutationCache, QueryCache, QueryClient, type QueryKey } from "@tanstack/react-query";
import { api, isBadRequest, isUnauthorized, type User } from "./api";

export const meKey = ["me"];

/** Loads the logged-in user, or null. */
export async function loadUser(): Promise<User | null> {
  try {
    return await api.me();
  } catch (err) {
    if (isUnauthorized(err)) {
      return null;
    }
    throw err;
  }
}

/** What belongs to nobody: who is logged in, and the languages. */
const stays = (key: QueryKey) => key[0] === meKey[0] || key[0] === "locales";

/**
 * Records who is logged in and forgets everything loaded for anyone else.
 * With null, App shows the login page; the URL stays, so logging in again
 * leads back to the same place.
 */
export function setUser(user: User | null) {
  queryClient.setQueryData(meKey, user);
  queryClient.removeQueries({ predicate: (query) => !stays(query.queryKey) });
}

// Any 401 means the session is gone, whichever request noticed it.
function onError(err: unknown) {
  if (isUnauthorized(err)) {
    setUser(null);
  }
}

export const queryClient: QueryClient = new QueryClient({
  queryCache: new QueryCache({ onError }),
  mutationCache: new MutationCache({ onError }),
  defaultOptions: {
    queries: {
      retry: (failures, err) => failures < 1 && !isUnauthorized(err) && !isBadRequest(err),
      refetchOnWindowFocus: true,
    },
  },
});
