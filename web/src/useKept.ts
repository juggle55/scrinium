import { useRef } from "react";

const maxOpened = 1000; // the server allows as many again for hits in texts

/**
 * What stays in the results of a search although it does not match any more: reading a
 * message must not remove it from a search for unread ones. It starts over with another
 * search. The hits in texts come in the same way.
 */
export function useKept(search: string, selected: number | undefined) {
  const kept = useRef({ search, ids: new Set<number>(), texts: new Set<number>() });
  if (kept.current.search !== search) {
    kept.current = { search, ids: new Set(), texts: new Set() };
  }
  if (selected !== undefined) {
    kept.current.ids.add(selected);
  }
  return {
    texts: kept.current.texts,
    ids: () => [...new Set([...[...kept.current.ids].slice(-maxOpened), ...kept.current.texts])],
  };
}
