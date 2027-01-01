import { useEffect } from "react";
import type { QueryClient } from "@tanstack/react-query";
import { checkVersion } from "./install";
import { api } from "./api";
import type { AccountStatus, LiveEvent, MailboxChanged, View } from "./api";
import {
  accountStatusKey, accountStatusQuery, accountsQuery, addressBooksQuery, calendarKeys, calendarsQuery, contactKeys, conversationKey, draftsQuery,
  importQuery, laterQuery, mailboxesQuery, outboxQuery, preferencesQuery, receivedQuery, reloadBirthdays, reloadContactMessages, reloadKeys,
  reloadLogins, reloadNewsletters, reloadRules, sharesKey, tagsQuery, taskListsQuery, templatesQuery, viewsQuery,
} from "./queries";
import { page, whenMissed } from "./missed.ts";
import { showsChange } from "./place.ts";
import { collector, reloadQueries } from "./reload";
import { loadUser, meKey, queryClient, setUser } from "./session";

const reconnectDelay = 5000;
const minReloadInterval = 500;

/** Keeps lists, counts and states current while mounted. */
export function useLiveUpdates() {
  useEffect(() => {
    const reload = reloader(queryClient);
    const { soon, end } = collector(queryClient);
    let source: EventSource;
    let timer: number | undefined;
    // While someone looks at this window, notifications wait.
    const name = Array.from(crypto.getRandomValues(new Uint8Array(12)), (b) => b.toString(16).padStart(2, "0")).join("");
    const tell = () => void api.setVisibility({ page: name, visible: document.visibilityState === "visible" }).catch(() => {});

    whenMissed({
      missed: () => {
        void reloadQueries(queryClient, { predicate: (query) => !!query.meta?.announced });
        // These are not announced themselves, but have something in them that is.
        soon(reloadKeys, reloadRules, reloadNewsletters);
      },
      silent: () => {
        source.close();
        page.lost();
        open();
      },
    });

    function open() {
      source = new EventSource(api.eventsUrl({ page: name }));
      source.onopen = () => {
        tell();
        void checkVersion();
      };
      const listen = (event: LiveEvent, handle: (e: MessageEvent<string>) => void) => source.addEventListener(event, handle);
      const on = (event: LiveEvent, handle: (data: string) => void) =>
        listen(event, (e) => {
          page.heard(e.lastEventId);
          handle(e.data);
        });
      listen("hello", (e) => page.hello(e.lastEventId));
      on("calendar.changed", () => soon(...calendarKeys));
      on("calendar.status", () => soon(calendarsQuery.queryKey, taskListsQuery.queryKey, receivedQuery.queryKey)); // it can be that of someone who shares a calendar
      on("contacts.changed", () => soon(...contactKeys, reloadBirthdays));
      on("contacts.status", () => soon(addressBooksQuery.queryKey, reloadBirthdays)); // an address book can be hidden now
      on("import.changed", () => soon(importQuery.queryKey));
      on("logins.changed", () => soon(reloadLogins));
      on("shares.changed", () => soon(sharesKey, receivedQuery.queryKey, mailboxesQuery.queryKey, viewsQuery.queryKey, ["messages"], ...calendarKeys, ...contactKeys));
      on("shares.logged", () => soon(sharesKey));
      on("preferences.changed", () => soon(preferencesQuery.queryKey));
      // Someone has logged this browser out. Nothing may stay on the screen.
      on("session.ended", () => setUser(null));
      on("drafts.changed", () => soon(draftsQuery.queryKey));
      on("later.changed", () => soon(laterQuery.queryKey));
      on("keys.changed", () => soon(reloadKeys));
      on("tags.changed", () => soon(tagsQuery.queryKey));
      on("accounts.changed", () => soon(accountsQuery.queryKey, accountStatusKey, mailboxesQuery.queryKey, viewsQuery.queryKey, calendarsQuery.queryKey, taskListsQuery.queryKey, addressBooksQuery.queryKey));
      on("templates.changed", () => soon(templatesQuery.queryKey));
      on("rules.changed", () => soon(accountsQuery.queryKey, reloadRules));
      on("outbox.changed", () => soon(outboxQuery.queryKey, reloadNewsletters));
      on("mailbox.changed", (data) => reload((JSON.parse(data) as MailboxChanged).mailboxId));
      on("mailbox.previews", (data) => reload((JSON.parse(data) as MailboxChanged).mailboxId, true));
      on("account.status", (data) => {
        const status = JSON.parse(data) as AccountStatus;
        const { queryKey } = accountStatusQuery(status.accountId);
        const before = queryClient.getQueryData(queryKey)?.state;
        queryClient.setQueryData(queryKey, status);
        // Whether scheduled messages can go out depends on it. Most of the time, there are none, and only the time of the last
        // sync is new.
        if (before !== status.state && queryClient.getQueryData(outboxQuery.queryKey)?.length !== 0) {
          soon(outboxQuery.queryKey);
        }
        if (status.state === "stopped" || status.state === "syncing") {
          // The account may need a new sign-in now, or have other settings, such as being read-only.
          soon(accountsQuery.queryKey);
        }
      });
      source.onerror = () => {
        page.lost();
        // The browser reconnects by itself, but gives up on an error status:
        // after a logout, or while a proxy cannot reach Scrinium.
        if (source.readyState === EventSource.CLOSED) {
          timer = window.setTimeout(() => {
            void loadUser().then((me) => me === null && setUser(null), () => {}); // the server may be gone
            open();
          }, reconnectDelay);
        }
      };
    }

    function close() {
      source.close();
      page.lost();
      window.clearTimeout(timer);
    }
    // Browsers keep pages that were left, to go back to, with their connections. Without
    // HTTP/2 there are only six for all pages together, and soon none for the next one.
    function back(e: PageTransitionEvent) {
      if (e.persisted) {
        // The session may have ended meanwhile, and nothing may stay on the screen then.
        void queryClient.invalidateQueries({ queryKey: meKey });
        open();
      }
    }

    open();
    document.addEventListener("visibilitychange", tell);
    window.addEventListener("pagehide", close);
    window.addEventListener("pageshow", back);
    return () => {
      document.removeEventListener("visibilitychange", tell);
      window.removeEventListener("pagehide", close);
      window.removeEventListener("pageshow", back);
      close();
      end();
      page.forget();
    };
  }, []);
}

/**
 * Collects changed mailboxes and reloads what is on screen, one reload at a
 * time. A first sync reports many changes, and each reload fetches every page
 * the user has scrolled through.
 */
function reloader(client: QueryClient) {
  const pending = new Set<number | "all">();
  // Folders where only the starts of texts have arrived, which changes no numbers.
  const previews = new Set<number>();
  let running = false;

  async function run() {
    running = true;
    while (pending.size + previews.size > 0) {
      const more = pending.size > 0;
      const changed = new Set([...pending, ...previews]);
      pending.clear();
      previews.clear();
      if (more) {
        await reloadQueries(client, { queryKey: mailboxesQuery.queryKey });
      }
      const boxes = client.getQueryData(mailboxesQuery.queryKey);
      // Other programs move messages there, and out of it. What waits for an answer is listed once its copy is among what was sent.
      if (more && [...changed].some((id) => id === "all" || ["later", "sent"].includes(boxes?.find((b) => b.id === id)?.role ?? ""))) {
        await reloadQueries(client, { queryKey: laterQuery.queryKey });
      }
      // Other programs store drafts there.
      if (more && [...changed].some((id) => boxes?.find((b) => b.id === id)?.role === "drafts")) {
        await reloadQueries(client, { queryKey: draftsQuery.queryKey });
      }
      if (more) {
        await reloadQueries(client, { queryKey: viewsQuery.queryKey });
        await reloadQueries(client, { queryKey: tagsQuery.queryKey });
      }
      const roles = [...changed].map((id) => boxes?.find((b) => b.id === id)?.role);
      await reloadQueries(client, {
        predicate: ({ queryKey: [kind, list, view] }) =>
          kind === "messages" &&
          (changed.has("all") || list === "search" || (list === "view" ? showsChange(view as View, roles) : list === "tag" ? showsChange("starred", roles) : changed.has(list as number))),
      });
      await reloadQueries(client, { queryKey: conversationKey });
      if (more) {
        await reloadContactMessages();
      }
      await new Promise((resolve) => setTimeout(resolve, minReloadInterval));
    }
    running = false;
  }

  return (mailbox: number | "all", onlyPreviews = false) => {
    if (onlyPreviews && mailbox !== "all") {
      previews.add(mailbox);
    } else {
      pending.add(mailbox);
    }
    if (!running) {
      void run();
    }
  };
}
