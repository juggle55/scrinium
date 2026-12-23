import { useEffect } from "react";
import type { QueryClient } from "@tanstack/react-query";
import { queryClient, meKey } from "./session";
import type { AccountStatus, Mailbox } from "./api";

export const mailboxesKey = ["mailboxes"];
export const statusKey = (accountId: number) => ["accountStatus", accountId];
export const outboxKey = ["outbox"];
export const draftsKey = ["drafts"];
export const calendarsKey = ["calendars"];
export const davAccountKey = ["davAccount"];
export const eventsKey = ["calendarEvents"];
export const eventKey = ["calendarEvent"];
export const messagesKey = (mailbox: number | "unified") => ["messages", mailbox];
export const searchKey = (query: string, mailbox?: number) => ["messages", "search", query, mailbox];

const reconnectDelay = 5000;
const minReloadInterval = 500;

/** Keeps lists, counts and states current while mounted. */
export function useLiveUpdates() {
  useEffect(() => {
    const reload = reloader(queryClient);
    let source: EventSource;
    let timer: number | undefined;

    function open() {
      source = new EventSource("/api/v1/events");
      source.onopen = () => {
        // Events from before the connection are lost, so load everything.
        reload("all");
        queryClient.invalidateQueries({ queryKey: ["accountStatus"] });
        queryClient.invalidateQueries({ queryKey: outboxKey });
        queryClient.invalidateQueries({ queryKey: draftsKey });
        reloadCalendar();
      };
      source.addEventListener("calendar.changed", reloadCalendar);
      source.addEventListener("calendar.status", () => queryClient.invalidateQueries({ queryKey: calendarsKey }));
      source.addEventListener("outbox.changed", () => queryClient.invalidateQueries({ queryKey: outboxKey }));
      source.addEventListener("mailbox.changed", (e) => reload(JSON.parse(e.data).mailboxId as number));
      source.addEventListener("account.status", (e) => {
        const status = JSON.parse(e.data) as AccountStatus;
        queryClient.setQueryData(statusKey(status.accountId), status);
        if (status.state === "stopped") {
          // The account may need a new sign-in now.
          queryClient.invalidateQueries({ queryKey: ["accounts"] });
        }
      });
      source.onerror = () => {
        // The browser reconnects by itself, but gives up on an error status:
        // after a logout, or while a proxy cannot reach Scrinium.
        if (source.readyState === EventSource.CLOSED) {
          timer = window.setTimeout(() => {
            queryClient.invalidateQueries({ queryKey: meKey });
            open();
          }, reconnectDelay);
        }
      };
    }

    open();
    return () => {
      source.close();
      window.clearTimeout(timer);
    };
  }, []);
}

function reloadCalendar() {
  for (const queryKey of [calendarsKey, eventsKey, eventKey]) {
    queryClient.invalidateQueries({ queryKey });
  }
}

/**
 * Collects changed mailboxes and reloads what is on screen, one reload at a
 * time. A first sync reports many changes, and each reload fetches every page
 * the user has scrolled through.
 */
function reloader(client: QueryClient) {
  const pending = new Set<number | "all">();
  let running = false;

  async function run() {
    running = true;
    while (pending.size > 0) {
      const changed = new Set(pending);
      pending.clear();
      await client.invalidateQueries({ queryKey: mailboxesKey });
      const boxes = client.getQueryData<Mailbox[]>(mailboxesKey);
      const inInbox = [...changed].some((id) => {
        const box = boxes?.find((b) => b.id === id);
        return !box || box.role === "inbox";
      });
      await client.invalidateQueries({
        predicate: ({ queryKey: [kind, mailbox] }) =>
          kind === "messages" &&
          (changed.has("all") || mailbox === "search" || (mailbox === "unified" ? inInbox : changed.has(mailbox as number))),
      });
      await new Promise((resolve) => setTimeout(resolve, minReloadInterval));
    }
    running = false;
  }

  return (mailbox: number | "all") => {
    pending.add(mailbox);
    if (!running) {
      void run();
    }
  };
}
