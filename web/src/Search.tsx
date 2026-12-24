import { useEffect, useRef, useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { api, type MessagePage } from "./api";
import { MenuButton } from "./Drawer";
import { AllFound, Best, useFound, type Elsewhere } from "./Found";
import { folderLabel } from "./folders";
import { t } from "./i18n";
import MessageList from "./MessageList";
import { accountsQuery, mailboxesQuery, searchKey } from "./queries";
import { navigate, usePageState } from "./router";
import { useShortcuts } from "./shortcuts";
import { useTextSearch, type TextSearch } from "./textSearch";
import { errorText } from "./ui";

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
  /** Search only this folder, or only one kind of things. */
  only?: Only;
  /** Where a list of contacts or events was left, see Found.tsx. */
  scroll?: number;
};

type Only = "here" | "mail" | Elsewhere;

export function openSearch(from: string, mailbox?: number, query = "") {
  navigate("/search", { state: { query, from, mailbox } satisfies SearchState });
}

export default function Search({ selected }: { selected?: number }) {
  const state: SearchState = { query: "", from: "/", ...usePageState<SearchState>() };
  const { query, from } = state;
  const mailbox = useQuery(mailboxesQuery).data?.find((m) => m.id === state.mailbox);
  const only = state.only === "here" && !state.mailbox ? undefined : state.only;
  const mailboxId = only === "here" ? state.mailbox : undefined;
  const inMail = only !== "contacts" && only !== "calendar";
  const found = useFound(query, only !== "here" && only !== "mail");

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
    const merged = { ...state, query: text.trim(), scroll: undefined, ...next };
    if (merged.query !== query || merged.only !== state.only) {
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
        <h1 className="sr-only">{t.search}</h1>
        <MenuButton />
        <input
          ref={input}
          type="search"
          aria-label={t.searching.label}
          placeholder={t.searching.label}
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
              if (inMail && text.trim() !== "") {
                setStartFor(JSON.stringify([text.trim(), mailboxId]));
              }
              e.currentTarget.blur(); // now the shortcuts work
            }
          }}
          // On phones the choice below goes to a second line.
          className="min-w-24 flex-1 rounded-md border border-zinc-300 bg-white px-3 py-1.5 text-base max-md:basis-[calc(100%-3rem)] md:text-sm dark:border-zinc-700 dark:bg-zinc-900"
        />
        <select
          aria-label={t.searching.where}
          value={only ?? ""}
          onChange={(e) => change({ only: (e.target.value || undefined) as Only | undefined })}
          className="max-w-40 rounded-md border border-zinc-300 bg-white px-2 py-1.5 text-base max-md:max-w-60 md:text-sm dark:border-zinc-700 dark:bg-zinc-900"
        >
          <option value="">{t.searching.everywhere}</option>
          <option value="mail">{t.searching.messages}</option>
          {mailbox && <option value="here">{t.searching.only({ folder: folderLabel(mailbox) })}</option>}
          <option value="contacts">{t.pages.contacts}</option>
          <option value="calendar">{t.pages.calendar}</option>
        </select>
        <button type="button" onClick={leave} className="rounded-md px-2 py-1.5 text-zinc-500 hover:underline max-md:ml-auto">
          {t.close}
        </button>
      </header>
      {query === "" ? (
        <Help />
      ) : !inMail ? (
        <AllFound key={only} only={only} found={found} />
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
            above={!only && <Best found={found} onAll={(only) => change({ only })} />}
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
      return t.searching.nothing;
    case "running":
      return t.searching.nothingYet;
    case "done":
      return t.searching.nothingAtAll;
  }
}

/** Offers to search message texts and tells how that is going. */
function Texts({ search, onStart, onCancel }: { search: TextSearch; onStart: () => void; onCancel: () => void }) {
  const accounts = useQuery(accountsQuery).data;
  const name = (id: number) => accounts?.find((a) => a.id === id)?.displayName ?? t.searching.anAccount;
  const { state, searching, errors, incomplete, found, stopped } = search;
  const running = state === "running";
  return (
    <div className="shrink-0 border-b border-zinc-200 px-4 py-2 text-sm dark:border-zinc-800">
      <div className="flex min-h-7 items-center gap-3">
        <p role="status" className="min-w-0 flex-1 text-zinc-500">
          {state === "off" && t.searching.withoutTexts}
          {running && (searching.length > 0 ? t.searching.runningIn({ accounts: searching.map(name).join(", ") }) : t.searching.running)}
          {running && found > 0 && ` ${t.searching.soFar({ n: found })}`}
          {state === "cancelled" && t.searching.cancelled({ n: found })}
          {state === "done" && t.searching.done({ n: found })}
        </p>
        <button
          type="button"
          onClick={running ? onCancel : onStart}
          className="shrink-0 rounded-md border border-zinc-300 px-3 py-1 font-medium dark:border-zinc-700"
        >
          {running ? t.cancel : state === "off" ? t.searching.start : t.searching.again}
        </button>
      </div>
      {errors.map((e) => (
        <p key={e.accountId} role="alert" className={`mt-1 ${errorText}`}>
          {name(e.accountId)}: {e.text}
        </p>
      ))}
      {incomplete && <p className="mt-1 text-zinc-500">{t.searching.incomplete}</p>}
      {stopped && <p className="mt-1 text-zinc-500">{t.searching.stopped[stopped]}</p>}
    </div>
  );
}

function Help() {
  return (
    <section className="mx-auto w-full max-w-md overflow-y-auto p-6 text-sm">
      <p className="text-zinc-500">{t.searching.help}</p>
      <dl className="mt-4 grid grid-cols-[auto_1fr] gap-x-6 gap-y-2">
        {Object.values(t.searching.examples).map(({ query, meaning }) => (
          <div key={query} className="contents">
            <dt className="font-mono text-xs leading-5">{query}</dt>
            <dd className="text-zinc-600 dark:text-zinc-400">{meaning}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}
