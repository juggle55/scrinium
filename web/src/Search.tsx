import { useEffect, useRef, useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { api, type MessagePage } from "./api";
import { folderLabel } from "./folders";
import { mailboxesKey, searchKey } from "./live";
import MessageList from "./MessageList";
import { navigate, usePageState } from "./router";
import { useShortcuts } from "./shortcuts";
import { MenuButton } from "./Sidebar";
import { useTextSearch, type TextSearch } from "./textSearch";

const typingDelay = 200;
const maxOpened = 1000; // the server allows as many again for hits in texts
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
  const kept = useRef({ search, ids: new Set<number>(), texts: new Set<number>() });
  if (kept.current.search !== search) {
    kept.current = { search, ids: new Set(), texts: new Set() };
  }
  if (selected !== undefined) {
    kept.current.ids.add(selected);
  }
  const load = (before: string, signal: AbortSignal): Promise<MessagePage> =>
    api.search({ query, mailboxId, timeZone, before, limit: 100, keep: keep() }, signal);
  const keep = () => [...new Set([...[...kept.current.ids].slice(-maxOpened), ...kept.current.texts])];

  const texts = useTextSearch({ query, mailboxId, timeZone }, kept.current.texts);
  // Enter may come before the last letters are searched for.
  const [startFor, setStartFor] = useState<string>();
  useEffect(() => {
    if (startFor === search) {
      setStartFor(undefined);
      void texts.start();
    }
  }, [startFor, search]);

  return (
    <>
      <header className="flex min-h-14 shrink-0 flex-wrap items-center gap-2 border-b border-zinc-200 px-4 py-2 text-sm dark:border-zinc-800">
        <h1 className="sr-only">Search</h1>
        <MenuButton />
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
              if (text.trim() !== "") {
                setStartFor(JSON.stringify([text.trim(), mailboxId]));
              }
              e.currentTarget.blur(); // now the shortcuts work
            }
          }}
          // On phones the choice of the folder goes to a second line.
          className={`min-w-24 flex-1 rounded-md border border-zinc-300 bg-white px-3 py-1.5 text-base md:text-sm dark:border-zinc-700 dark:bg-zinc-900 ${
            mailbox ? "max-md:basis-[calc(100%-3rem)]" : ""
          }`}
        />
        {mailbox && (
          <select
            aria-label="Where to search"
            value={here ? "here" : "everywhere"}
            onChange={(e) => change({ here: e.target.value === "here" })}
            className="max-w-40 rounded-md border border-zinc-300 bg-white px-2 py-1.5 text-base max-md:max-w-60 md:text-sm dark:border-zinc-700 dark:bg-zinc-900"
          >
            <option value="everywhere">Everywhere</option>
            <option value="here">Only {folderLabel(mailbox)}</option>
          </select>
        )}
        <button type="button" onClick={leave} className="rounded-md px-2 py-1.5 text-zinc-500 hover:underline max-md:ml-auto">
          Close
        </button>
      </header>
      {query === "" ? (
        <Help />
      ) : (
        <>
          <Texts search={texts.search} onStart={() => void texts.start()} onCancel={texts.cancel} />
          <MessageList
            queryKey={searchKey(query, mailboxId)}
            load={load}
            placeholder={keepPreviousData}
            path="/search"
            selected={selected}
            onLeave={leave}
            showFolders
            keepInPlace
            emptyText={emptyText(texts.search)}
          />
        </>
      )}
    </>
  );
}

function emptyText({ state }: TextSearch): string {
  switch (state) {
    case "off":
    case "cancelled":
      return "Nothing found in subjects and names.";
    case "running":
      return "Nothing found yet.";
    case "done":
      return "Nothing found. Some mail servers only find whole words or their beginnings, and need the exact accents.";
  }
}

/** Offers to search message texts and tells how that is going. */
function Texts({ search, onStart, onCancel }: { search: TextSearch; onStart: () => void; onCancel: () => void }) {
  const accounts = useQuery({ queryKey: ["accounts"], queryFn: api.accounts }).data;
  const name = (id: number) => accounts?.find((a) => a.id === id)?.displayName ?? "an account";
  const { state, searching, errors, incomplete, found, stopped } = search;
  const running = state === "running";
  const messages = `${found} more ${found === 1 ? "message" : "messages"}`;
  return (
    <div className="shrink-0 border-b border-zinc-200 px-4 py-2 text-sm dark:border-zinc-800">
      <div className="flex min-h-7 items-center gap-3">
        <p role="status" className="min-w-0 flex-1 text-zinc-500">
          {state === "off" && "Subjects and names only."}
          {running && `Searching message texts${searching.length > 0 ? ` in ${searching.map(name).join(", ")}` : ""}…`}
          {running && found > 0 && ` ${messages} so far.`}
          {state === "cancelled" && `Cancelled. ${messages} found in texts.`}
          {state === "done" && `${messages} found in texts.`}
        </p>
        <button
          type="button"
          onClick={running ? onCancel : onStart}
          className="shrink-0 rounded-md border border-zinc-300 px-3 py-1 font-medium dark:border-zinc-700"
        >
          {running ? "Cancel" : state === "off" ? "Search message texts" : "Search again"}
        </button>
      </div>
      {errors.map((e) => (
        <p key={e.accountId} role="alert" className="mt-1 text-red-700 dark:text-red-300">
          {name(e.accountId)}: {e.text}
        </p>
      ))}
      {incomplete && (
        <p className="mt-1 text-zinc-500">Some matching messages are still loading. Search again in a while.</p>
      )}
      {stopped && <p className="mt-1 text-zinc-500">{stoppedTexts[stopped]}</p>}
    </div>
  );
}

const stoppedTexts = {
  limit: "There are more. Add a word or a filter to narrow the search.",
  replaced: "Stopped, because you started another search in a different window.",
  failed: "The connection to Scrinium was lost, so the search is not complete.",
};

function Help() {
  return (
    <section className="mx-auto w-full max-w-md overflow-y-auto p-6 text-sm">
      <p className="text-zinc-500">
        Finds subjects and people while you type. Press Enter to search message texts, too. Trash and Junk are left out,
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
