import { MutationCache, QueryCache, QueryClient, queryOptions, type QueryKey } from "@tanstack/react-query";
import { api, ApiError, isBadRequest, isUnauthorized, type User } from "./api";
import { page } from "./missed.ts";
import { moveOn, stay } from "./router.ts";
import { createStore } from "./store";

export const meKey = ["me"];

/** What the login page says to someone who has ended their own access. */
export const farewell = createStore("");

/** Whether there is no user at all yet. Known once loadUser has answered null. */
export const needsSetup = createStore(false);

/** Loads the logged-in user, or null. */
export async function loadUser(): Promise<User | null> {
  try {
    return await api.me();
  } catch (err) {
    if (isUnauthorized(err)) {
      needsSetup.set((err as ApiError).code === "setupNeeded");
      return null;
    }
    throw err;
  }
}

/** Who is logged in. If this is the first to notice that nobody is, the page is held as in setUser. */
export const meQuery = queryOptions({
  queryKey: meKey,
  queryFn: async () => {
    const user = await loadUser();
    if (!user) {
      stay();
    }
    return user;
  },
});

/** What belongs to nobody: who is logged in, and the languages. */
const stays = (key: QueryKey) => key[0] === meKey[0] || key[0] === "locales";

/**
 * Records who is logged in and forgets everything loaded for anyone else.
 * With null, App shows the login page; the URL stays, so logging in again
 * leads back to the same place.
 */
export function setUser(user: User | null) {
  if (user) {
    farewell.set("");
    moveOn();
  } else {
    stay(); // at once: the components hear of it a moment later
  }
  queryClient.setQueryData(meKey, user);
  queryClient.removeQueries({ predicate: (query) => !stays(query.queryKey) });
  page.forget(); // what was loaded until now is gone. Not when the connection ends: what is on the page then still counts
}

// Any 401 means the session is gone, whichever request noticed it.
function onError(err: unknown) {
  if (isUnauthorized(err)) {
    setUser(null);
  } else if (err instanceof ApiError && err.code === "onlyAdministrators") {
    // Someone has taken the role back, so the pages for it go away.
    void queryClient.invalidateQueries({ queryKey: meKey });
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
