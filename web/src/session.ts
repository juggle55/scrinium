import { MutationCache, QueryCache, QueryClient, type QueryKey } from "@tanstack/react-query";
import { isBadRequest, isUnauthorized, type User } from "./api";

export const meKey = ["me"];

const isMe = (key: QueryKey) => key[0] === meKey[0];

/**
 * Records who is logged in and forgets everything loaded for anyone else.
 * With null, App shows the login page; the URL stays, so logging in again
 * leads back to the same place.
 */
export function setUser(user: User | null) {
  queryClient.setQueryData(meKey, user);
  queryClient.removeQueries({ predicate: (query) => !isMe(query.queryKey) });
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
