import { useEffect, useRef, useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { api, type MessagePage } from "./api";
import { folderLabel } from "./folders";
import { mailboxesKey, searchKey } from "./live";
import MessageList from "./MessageList";
import { navigate, usePageState } from "./router";
import { useShortcuts } from "./shortcuts";

const typingDelay = 200;
const maxKept = 1000; // the server's limit
const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone;

/** Kept in the browser history, so that search terms are not in the address. */
type SearchState = {
  query: string;
  /** The page to return to. */
  from: string;
  /** The folder the search was opened from. */
  mailbox?: number;
  /** Search only this folder. */
  here?: boolean;
};

export function openSearch(from: string, mailbox?: number) {
  navigate("/search", { state: { query: "", from, mailbox } satisfies SearchState });
}

const examples = [
  ["from:anna", "Sender"],
  ["to:anna", "Recipient, also in copy"],
  ["subject:invoice", "Subject"],
  ["in:archive", "Folder"],
  ["is:unread", "Also is:read and is:flagged"],
  ["has:attachment", "With attachments"],
  ["after:2026-01-31", "Received on this day or later"],
  ["before:2026-01-31", "Received before this day"],
  ['"annual report"', "Exactly these words"],
  ["-newsletter", "Without this word. Also works with filters"],
];

export default function Search({ selected }: { selected?: number }) {
  const state: SearchState = { query: "", from: "/", ...usePageState<SearchState>() };
  const { query, from, here } = state;
  const mailbox = useQuery({ queryKey: mailboxesKey, queryFn: api.mailboxes }).data?.find((m) => m.id === state.mailbox);
  const mailboxId = here ? state.mailbox : undefined;

  const input = useRef<HTMLInputElement>(null);
  const [text, setText] = useState(query);
  const timer = useRef<number>(undefined);
  const sent = useRef(query);
  if (sent.current !== query) {
    // Someone went back or forward in the history.
    sent.current = query;
    setText(query);
  }
  useEffect(() => () => window.clearTimeout(timer.current), []);

  function change(next: Partial<SearchState>) {
    window.clearTimeout(timer.current);
    const merged = { ...state, query: text.trim(), ...next };
    if (merged.query !== query || merged.here !== here) {
      sent.current = merged.query;
      navigate("/search", { replace: true, state: merged });
    }
  }
  function type(value: string) {
    setText(value);
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => change({ query: value.trim() }), typingDelay);
  }
  const leave = () => navigate(from, { replace: true });

  useShortcuts({
    "/": () => input.current?.select(),
    // With results, the list decides what Escape closes.
    ...(query === "" && { Escape: leave }),
  });

  // Reading a message must not remove it from a search for unread ones.
  const search = JSON.stringify([query, mailboxId]);
  const kept = useRef({ search, ids: new Set<number>() });
  if (kept.current.search !== search) {
    kept.current = { search, ids: new Set() };
  }
  if (selected !== undefined) {
    kept.current.ids.add(selected);
  }
  const load = (before: string, signal: AbortSignal): Promise<MessagePage> =>
    api.search({ query, mailboxId, timeZone, before, limit: 100, keep: [...kept.current.ids].slice(-maxKept) }, signal);

  return (
    <>
      <header className="flex min-h-14 shrink-0 flex-wrap items-center gap-2 border-b border-zinc-200 px-4 py-2 text-sm dark:border-zinc-800">
        <h1 className="sr-only">Search</h1>
        <input
          ref={input}
          type="search"
          aria-label="Search messages"
          placeholder="Search messages"
          autoFocus={query === ""}
          autoComplete="off"
          spellCheck={false}
          maxLength={500}
          value={text}
          onChange={(e) => type(e.target.value)}
          onKeyDown={(e) => {
            if (e.nativeEvent.isComposing) {
              return;
            }
            if (e.key === "Escape") {
              e.preventDefault();
              leave();
            } else if (e.key === "Enter") {
              change({});
              e.currentTarget.blur(); // now the shortcuts work
            }
          }}
          className="min-w-24 flex-1 rounded-md border border-zinc-300 bg-white px-3 py-1.5 dark:border-zinc-700 dark:bg-zinc-900"
        />
        {mailbox && (
          <select
            aria-label="Where to search"
            value={here ? "here" : "everywhere"}
            onChange={(e) => change({ here: e.target.value === "here" })}
            className="max-w-40 rounded-md border border-zinc-300 bg-white px-2 py-1.5 dark:border-zinc-700 dark:bg-zinc-900"
          >
            <option value="everywhere">Everywhere</option>
            <option value="here">Only {folderLabel(mailbox)}</option>
          </select>
        )}
        <button type="button" onClick={leave} className="rounded-md px-2 py-1.5 text-zinc-500 hover:underline">
          Close
        </button>
      </header>
      {query === "" ? (
        <Help />
      ) : (
        <MessageList
          queryKey={searchKey(query, mailboxId)}
          load={load}
          placeholder={keepPreviousData}
          path="/search"
          selected={selected}
          onLeave={leave}
          showFolders
          emptyText="Nothing found. Scrinium searches subjects, people and the first lines of messages that were opened before."
        />
      )}
    </>
  );
}

function Help() {
  return (
    <section className="mx-auto w-full max-w-md overflow-y-auto p-6 text-sm">
      <p className="text-zinc-500">
        Searches subjects, people and the first lines of messages that were opened before. Trash and Junk are left out,
        unless you name them.
      </p>
      <dl className="mt-4 grid grid-cols-[auto_1fr] gap-x-6 gap-y-2">
        {examples.map(([example, meaning]) => (
          <div key={example} className="contents">
            <dt className="font-mono text-xs leading-5">{example}</dt>
            <dd className="text-zinc-600 dark:text-zinc-400">{meaning}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}
