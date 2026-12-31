import { useEffect, useRef, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { showDialog } from "./actions";
import { api, type MessagePage } from "./api";
import { currentZone } from "./calendar/zone.ts";
import { filterQueries, knownFilter, type Filter, type FilterState } from "./filters.ts";
import { folderLabel } from "./folders";
import { useStatuses } from "./frame/statuses";
import { say, t } from "./i18n";
import { ListHead } from "./ListHead";
import MessageList from "./MessageList";
import { accountPath, chosenAccount, type List, type Place } from "./place.ts";
import { mailAccountsQuery, mailboxesQuery, messagesKey, searchKey, tagKey, tagsQuery, viewKey, viewsQuery, type SearchScope } from "./queries";
import { navigate, pageState, usePageState } from "./router";
import { useScreen } from "./screen";
import { areaPath } from "./settings/areas.ts";
import { openSearch } from "./Search";
import { Button } from "./ui/Button";
import { Chip } from "./ui/Chip";
import { FloatingButton } from "./ui/FloatingButton";
import { IconButton } from "./ui/IconButton";
import { SearchButton } from "./ui/SearchField";
import { tagFilter } from "./tags.ts";
import type { Part } from "./useBlocks";
import { useKept } from "./useKept";
import { useChosenShare } from "./useShares";
import { useWrite } from "./write";

type Props = {
  place: Place;
  list: List;
  /** The open message, or the one that the form for writing was opened from. */
  selected?: number;
  /** That form, in the place of the message. */
  writing?: ReactNode;
};

/** A folder, or one kind of folder of all accounts, with the open message. Remount it to switch to another. */
export default function MailPage({ place, list, selected, writing }: Props) {
  const accounts = useQuery(mailAccountsQuery).data;
  const mailboxes = useQuery(mailboxesQuery).data;
  const views = useQuery(viewsQuery).data;
  const screen = useScreen();
  const phone = screen === "phone";
  const filter = knownFilter(usePageState<FilterState>());
  const { path } = place;

  const view = "view" in list ? list : undefined;
  const tags = useQuery(tagsQuery).data?.tags;
  const tag = "tag" in list ? tags?.find((x) => x.id === list.tag) : undefined;
  const mailbox = "mailbox" in list ? mailboxes?.find((m) => m.id === list.mailbox) : undefined;
  const accountId = view ? view.account : chosenAccount(list, mailboxes);
  const account = accounts?.find((a) => a.id === accountId);
  const summary = views?.find((v) => v.view === view?.view);
  const unread = tag?.unread ?? mailbox?.unread ?? (accountId ? summary?.accounts.find((a) => a.accountId === accountId)?.unread : summary?.unread) ?? 0;

  const query = filter && [tag && tagFilter(tag.name), filterQueries[filter]].filter(Boolean).join(" ");
  const scope: SearchScope = view ? { view: view.view, accountId: view.account } : { mailboxId: "mailbox" in list ? list.mailbox : 0 };
  const kept = useKept(JSON.stringify([query, scope]), selected);
  function load({ places, ...part }: Part, signal: AbortSignal, grouped: boolean): Promise<MessagePage> {
    if (query) {
      return api.search({ query, ...scope, timeZone: currentZone(), ...part, keep: kept.ids() }, signal);
    }
    const page = { ...part, places, grouped };
    if ("tag" in list) {
      return api.taggedMessages(list.tag, page);
    }
    return view ? api.viewMessages(view.view, { account: view.account, ...page }) : api.listMessages({ mailbox: scope.mailboxId ?? 0, ...page });
  }

  /** The trash or the junk folder that is shown, or those of all accounts. Only one's own. */
  const toEmpty = (mailboxes ?? []).filter((b) => {
    const owner = accounts?.find((a) => a.id === b.accountId);
    const shown = view ? view.view === b.role && (view.account ? view.account === b.accountId : owner?.enabled) : b.id === mailbox?.id;
    return shown && !b.shared && owner && !owner.readOnly && (b.role === "trash" || b.role === "junk");
  });

  const { write, sender, isPending } = useWrite(accountId);
  const search = () => openSearch(path, "mailbox" in list ? list.mailbox : undefined);
  const title = view ? (view.account && view.view === "inbox" ? t.folders.inbox : t.views[view.view]) : mailbox ? folderLabel(mailbox) : (tag?.name ?? "");
  const share = useChosenShare(list);
  // For when it ends while the folder is open.
  const owner = useRef("");
  owner.current = share?.owner ?? owner.current;
  const where = share ? t.received.fromOwner({ owner: share.owner }) : (account?.name ?? (phone && (view || tag) ? t.frame.allAccounts : ""));
  const head = (name: string) => (
    <ListHead
      title={name}
      detail={[where, unread > 0 && t.pages.unread({ n: unread })].filter(Boolean).join(" · ")}
      below={selected !== undefined || !!writing}
      actions={
        <>
          {toEmpty.length > 0 && (
            <Chip aria-haspopup="dialog" className="mr-2 self-center" onClick={() => showDialog({ kind: "emptyFolders", folders: toEmpty })}>
              {t.folder.empty}
            </Chip>
          )}
          {/* A folder of one account. A view of several has no owner of its own. */}
          {mailbox && !mailbox.shared && <IconButton icon="shared" label={t.sharing.shareOne({ name })} onClick={() => showDialog({ kind: "share", target: { kind: "mailbox", id: mailbox.id, name } })} />}
          {phone && <IconButton icon="search" label={t.search} shortcut="/" onClick={search} />}
        </>
      }
    >
      <SearchButton label={t.list.searchAll} onClick={search} className="mx-4.5 w-[calc(100%-2.25rem)]" />
    </ListHead>
  );

  // Someone may have no account, and still something that others share.
  const nothing = accounts?.length === 0 && !mailbox?.shared && !owner.current && !(view?.view === "inbox" && summary);
  if (writing && (nothing || "waiting" in list || (mailboxes && tags && !view && !mailbox && !tag))) {
    return writing;
  }
  if (nothing) {
    return (
      <Alone head={head(title)}>
        <p className="text-muted">{t.list.addAccount}</p>
        <Button kind="main" onClick={() => navigate(areaPath("accounts"))}>
          {t.openSettings}
        </Button>
      </Alone>
    );
  }
  if ("waiting" in list) {
    return <Waiting account={list.waiting} />;
  }
  if ("tag" in list && tags && !tag) {
    return (
      <Alone head={head(t.tags.gone)}>
        <p className="text-muted">{t.tags.goneText}</p>
      </Alone>
    );
  }
  if (mailboxes && !view && !mailbox && !("tag" in list)) {
    return (
      <Alone head={head(t.list.noFolder)}>
        <p className="text-muted">{owner.current ? t.received.ended({ owner: owner.current }) : t.list.noFolderText}</p>
      </Alone>
    );
  }
  return (
    <MessageList
      queryKey={query ? searchKey(query, scope) : view ? viewKey(view.view, view.account) : "tag" in list ? tagKey(list.tag) : messagesKey(scope.mailboxId ?? 0)}
      load={load}
      path={path}
      selected={selected}
      writing={writing}
      title={title}
      head={head(title)}
      tools={<Filters filter={filter} without={view?.view === "starred" ? "starred" : undefined} />}
      // Without a second account, the buttons would all be the same.
      showAccounts={((!!view && !view.account) || !!tag) && (accounts?.length ?? 0) + (summary?.shared?.length ?? 0) > 1}
      showFolders={view?.view === "starred" || !!tag}
      emptyText={filter ? t.list.noMatch : tag ? t.tags.empty : view ? t.list.empty : t.list.emptyFolder}
      floating={
        phone &&
        sender !== undefined && (
          <FloatingButton icon="compose" data-floating disabled={isPending} onClick={() => write()}>
            {t.frame.write}
          </FloatingButton>
        )
      }
    />
  );
}

function Filters({ filter, without }: { filter?: Filter; without?: Filter }) {
  const show = (next?: Filter) => {
    if (next !== filter) {
      const { filter: _, ...state } = (pageState() ?? {}) as FilterState;
      navigate(window.location.pathname, { replace: true, state: next ? { ...state, filter: next } : state });
    }
  };
  return (
    <>
      <Chip pressed={!filter} onClick={() => show()}>
        {t.list.filters.all}
      </Chip>
      {(Object.keys(filterQueries) as Filter[])
        .filter((f) => f !== without)
        .map((f) => (
          <Chip key={f} pressed={f === filter} onClick={() => show(f)}>
            {t.list.filters[f]}
          </Chip>
        ))}
    </>
  );
}

/** A page of the mail without a list. */
function Alone({ head, children }: { head: ReactNode; children: ReactNode }) {
  return (
    <main className="flex min-w-0 flex-1 flex-col bg-surface-list">
      {head}
      <div className="space-y-4 p-6 text-center text-14">{children}</div>
    </main>
  );
}

/** Until an account has an inbox. */
function Waiting({ account }: { account: number }) {
  const mailboxes = useQuery(mailboxesQuery).data;
  const found = useQuery(mailAccountsQuery).data?.find((a) => a.id === account);
  const status = useStatuses().get(account);
  const path = accountPath(account, mailboxes);
  const there = mailboxes && !path.startsWith("/account/");
  useEffect(() => {
    if (there) {
      navigate(path, { replace: true });
    }
  }, [there, path]);
  return (
    <Alone head={<ListHead title={found?.name ?? t.list.noFolder} />}>
      <p className="text-muted">{found ? t.list.waiting : t.list.noFolderText}</p>
      {status?.lastError && <p className="text-danger">{say(status.lastError)}</p>}
    </Alone>
  );
}
