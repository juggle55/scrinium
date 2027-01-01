import { useRef } from "react";
import { useQuery, type QueryKey } from "@tanstack/react-query";

type Options<T> = {
  queryKey: QueryKey;
  queryFn: () => Promise<T>;
  enabled?: boolean;
  retry?: boolean | ((count: number, err: Error) => boolean);
};

/**
 * Loads what a form begins with, each time it is opened, and then leaves it alone. What is left of the last time does not
 * count: the browser throws it away only a moment after the form is closed, and on a busy computer later. It has nothing of
 * what was written since, and the next change would store it like that.
 */
export function useLoadedOnce<T>(options: Options<T>) {
  const query = useQuery({ ...options, gcTime: 0, refetchOnWindowFocus: false, refetchOnReconnect: false });
  const name = JSON.stringify(options.queryKey);
  /** What was loaded since the form is open. It stays, also if loading it again fails. */
  const loaded = useRef<string>(undefined);
  if (query.isSuccess && query.isFetchedAfterMount && !query.isFetching) {
    loaded.current = name;
  }
  const data = loaded.current === name ? query.data : undefined;
  return { data, error: data === undefined ? query.error : null, refetch: query.refetch };
}
