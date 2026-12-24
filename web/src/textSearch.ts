import { useEffect, useRef, useState } from "react";
import { api, isUnauthorized, requestLines, type SearchRequest, type TextSearchLine } from "./api";
import { say } from "./i18n";
import { queryClient, setUser } from "./session";

export type TextSearch = {
  state: "off" | "running" | "done" | "cancelled";
  /** Accounts that are still searched. */
  searching: number[];
  errors: { accountId: number; text: string }[];
  incomplete: boolean;
  found: number;
  stopped?: "replaced" | "limit" | "failed";
};

const off: TextSearch = { state: "off", searching: [], errors: [], incomplete: false, found: 0 };
const reloadDelay = 300;

/**
 * Searches message texts on the mail servers when start is called. It adds the
 * ids of what it finds to hits and then loads the list again. Another query
 * or leaving the page ends the search.
 */
export function useTextSearch(request: Pick<SearchRequest, "query" | "mailboxId" | "timeZone">, hits: Set<number>) {
  const key = JSON.stringify(request);
  const [current, setCurrent] = useState({ key, search: off });
  const running = useRef<AbortController>(undefined);
  const timer = useRef<number>(undefined);
  useEffect(
    () => () => {
      running.current?.abort();
      window.clearTimeout(timer.current);
    },
    [key],
  );

  async function start() {
    running.current?.abort();
    const controller = new AbortController();
    running.current = controller;
    let search: TextSearch = { ...off, state: "running" };
    const update = (patch: Partial<TextSearch>) => {
      if (running.current === controller && !controller.signal.aborted) {
        search = { ...search, ...patch };
        setCurrent({ key, search });
      }
    };
    update({});
    try {
      await requestLines<TextSearchLine>(api.searchTextsUrl(), request, controller.signal, (line) => {
        if (controller.signal.aborted) {
          return;
        }
        if (line.accounts) {
          update({ searching: line.accounts });
        }
        if (line.ids) {
          line.ids.forEach((id) => hits.add(id));
          update({ found: search.found + line.ids.length });
          window.clearTimeout(timer.current);
          timer.current = window.setTimeout(reload, reloadDelay);
        }
        if (line.done) {
          update({
            searching: search.searching.filter((id) => id !== line.accountId),
            errors: line.error ? [...search.errors, { accountId: line.accountId!, text: say(line.error) }] : search.errors,
            incomplete: search.incomplete || !!line.incomplete,
          });
        }
        if (line.stopped) {
          update({ stopped: line.stopped, searching: [] });
        }
      });
      // Without a word about every account, the connection was cut.
      update({ state: "done", searching: [], stopped: search.searching.length > 0 ? "failed" : search.stopped });
    } catch (err) {
      if (!controller.signal.aborted && isUnauthorized(err)) {
        setUser(null);
      }
      update({ state: "done", searching: [], stopped: "failed" });
    }
  }

  function cancel() {
    running.current?.abort();
    setCurrent(({ key, search }) => ({ key, search: { ...search, state: "cancelled", searching: [] } }));
  }

  return { search: current.key === key ? current.search : off, start, cancel };
}

const reload = () => queryClient.invalidateQueries({ queryKey: ["messages", "search"] });
