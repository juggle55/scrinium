import { useEffect, useRef, useState, type ReactNode } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { api, type MessagePage } from "./api";
import { currentZone } from "./calendar/zone.ts";
import { AllFound, Best, useFound, type Elsewhere } from "./Found";
import { folderLabel } from "./folders";
import { t } from "./i18n";
import { ListHead } from "./ListHead";
import MessageList from "./MessageList";
import { accountsQuery, mailboxesQuery, searchKey } from "./queries";
import { stateBesideForm } from "./drafts";
import { navigate, usePageState } from "./router";
import { useScreen } from "./screen";
import { useShortcuts } from "./shortcuts";
import { useTextSearch, type TextSearch } from "./textSearch";
import { Button } from "./ui/Button";
import { errorText } from "./ui/classes";
import { IconButton } from "./ui/IconButton";
import { SearchField } from "./ui/SearchField";
import { useKept } from "./useKept";
import { useHasTasks } from "./tasks/useTasks.ts";
import { useShares } from "./useShares";

const typingDelay = 200;

/** Kept in the browser history, so that search terms are not in the address. */
type SearchState = {
  query: string;
  /** The page to return to, and what it had stored. */
  from: string;
  fromState?: unknown;
  /** The folder the search was opened from. */
  mailbox?: number;
  /** Search only this folder, or only one kind of things. */
  only?: Only;
  /** Where a list of contacts or events was left, see Found.tsx. */
  scroll?: number;
};

type Only = "here" | "mail" | Elsewhere;

export function openSearch(from: string, mailbox?: number, query = "") {
  navigate("/search", { state: { query, from, fromState: stateBesideForm() ?? undefined, mailbox } satisfies SearchState });
}

/** Where the search was opened, whose folders stay beside it. */
export const searchedFrom = (state: unknown) => (state as Partial<SearchState> | null)?.from ?? "/";

/** selected and writing are as for MailPage. */
export default function Search({ selected, writing }: { selected?: number; writing?: ReactNode }) {
  const state: SearchState = { query: "", from: "/", ...usePageState<SearchState>() };
  const { query, from } = state;
  const phone = useScreen() === "phone";
  const hasTasks = useHasTasks();
  const accounts = useQuery(accountsQuery).data;
  const shares = useShares();
  const mailbox = useQuery(mailboxesQuery).data?.find((m) => m.id === state.mailbox);
  const only = state.only === "here" && !state.mailbox ? undefined : state.only;
  const mailboxId = only === "here" ? state.mailbox : undefined;
  const inMail = only !== "contacts" && only !== "calendar" && only !== "tasks";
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
      // Another search closes a message, but not what is being written.
      navigate(writing ? window.location.pathname : "/search", { replace: true, state: merged });
    }
  }
  function type(value: string) {
    setText(value);
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => change({ query: value.trim() }), typingDelay);
  }
  const leave = () => navigate(from, { replace: true, state: state.fromState ?? null });

  useShortcuts({
    "/": () => input.current?.select(),
    // With results, the list decides what Escape closes.
    ...(query === "" && !writing && { Escape: leave }),
  });

  const search = JSON.stringify([query, mailboxId]);
  const kept = useKept(search, writing ? undefined : selected); // another search need not keep what is being answered
  const load = (before: string, signal: AbortSignal): Promise<MessagePage> =>
    api.search({ query, mailboxId, timeZone: currentZone(), before, limit: 100, keep: kept.ids() }, signal);

  const texts = useTextSearch({ query, mailboxId, timeZone: currentZone() }, kept.texts);
  // Enter may come before the last letters are searched for.
  const [startFor, setStartFor] = useState<string>();
  useEffect(() => {
    if (startFor === search) {
      setStartFor(undefined);
      void texts.start();
    }
  }, [startFor, search]);

  const head = (
    <>
      <ListHead title={t.search} below={selected !== undefined || !!writing} actions={<IconButton icon="close" label={t.close} onClick={leave} />} />
      <div className="shrink-0 px-4.5 pb-2.5 max-md:px-3.5 max-md:pt-2.5">
        <SearchField
          ref={input}
          label={t.searching.label}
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
        />
        <select
          aria-label={t.searching.where}
          value={only ?? ""}
          onChange={(e) => change({ only: (e.target.value || undefined) as Only | undefined })}
          className="mt-2 h-11 w-full rounded-control border border-line-strong bg-surface-raised px-2.5 text-14 max-md:h-12 max-md:text-16"
        >
          <option value="">{t.searching.everywhere}</option>
          <option value="mail">{t.searching.messages}</option>
          {mailbox && <option value="here">{t.searching.only({ folder: folderLabel(mailbox) })}</option>}
          <option value="contacts">{t.pages.contacts}</option>
          <option value="calendar">{t.pages.calendar}</option>
          {hasTasks && <option value="tasks">{t.pages.tasks}</option>}
        </select>
      </div>
      {query !== "" && inMail && <Texts search={texts.search} onStart={() => void texts.start()} onCancel={texts.cancel} />}
    </>
  );
  if (query === "" || !inMail) {
    return (
      <Beside head={head} title={t.search} phone={phone} writing={writing}>
        {query === "" ? <Help /> : <AllFound key={only} only={only as Elsewhere} found={found} />}
      </Beside>
    );
  }
  return (
    <MessageList
      queryKey={searchKey(query, { mailboxId })}
      load={load}
      placeholder={keepPreviousData}
      path="/search"
      selected={selected}
      writing={writing}
      onLeave={leave}
      title={t.search}
      head={head}
      showAccounts={!mailboxId && (accounts?.length ?? 0) + shares.length > 1}
      showFolders
      keepInPlace
      above={!only && <Best found={found} onAll={(only) => change({ only })} />}
      emptyText={emptyText(texts.search)}
    />
  );
}

/** What is no list of messages, in the same place. */
function Beside({ head, title, phone, writing, children }: { head: ReactNode; title: string; phone: boolean; writing: ReactNode; children: ReactNode }) {
  return (
    <>
      <div
        data-list
        role={phone && !writing ? "main" : "region"}
        aria-label={title}
        className={`${phone && writing ? "hidden" : "flex"} min-h-0 w-full min-w-0 flex-col bg-surface-list md:box-content md:w-[clamp(18rem,36%,25rem)] md:shrink-0 md:border-r md:border-line wide:w-100 min-[100rem]:w-110`}
      >
        {head}
        {children}
      </div>
      {writing || (!phone && <main className="min-w-0 flex-1 bg-surface-read" />)}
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
  const shares = useShares();
  const name = (id: number) => accounts?.find((a) => a.id === id)?.displayName ?? shares.find((s) => s.accountId === id)?.owner ?? t.searching.anAccount;
  const { state, searching, errors, incomplete, found, stopped } = search;
  const running = state === "running";
  return (
    <div className="shrink-0 border-b border-line px-4.5 pb-2.5 text-13 max-md:px-3.5">
      <div className="flex min-h-7 items-center gap-3">
        <p role="status" className="min-w-0 flex-1 text-muted">
          {state === "off" && t.searching.withoutTexts}
          {running && (searching.length > 0 ? t.searching.runningIn({ accounts: searching.map(name).join(", ") }) : t.searching.running)}
          {running && found > 0 && ` ${t.searching.soFar({ n: found })}`}
          {state === "cancelled" && t.searching.cancelled({ n: found })}
          {state === "done" && t.searching.done({ n: found })}
        </p>
        <Button onClick={running ? onCancel : onStart} className="shrink-0 px-3">
          {running ? t.cancel : state === "off" ? t.searching.start : t.searching.again}
        </Button>
      </div>
      {errors.map((e) => (
        <p key={e.accountId} role="alert" className={`mt-1 ${errorText}`}>
          {name(e.accountId)}: {e.text}
        </p>
      ))}
      {incomplete && <p className="mt-1 text-muted">{t.searching.incomplete}</p>}
      {stopped && <p className="mt-1 text-muted">{t.searching.stopped[stopped]}</p>}
    </div>
  );
}

function Help() {
  return (
    <section className="min-h-0 w-full flex-1 overflow-y-auto px-4.5 py-3 text-14">
      <p className="text-muted">{t.searching.help}</p>
      <dl className="mt-4 grid grid-cols-[auto_1fr] gap-x-6 gap-y-2">
        {Object.values(t.searching.examples).map(({ query, meaning }) => (
          <div key={query} className="contents">
            <dt className="font-mono text-12 leading-5">{query}</dt>
            <dd className="text-muted">{meaning}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}
