import { useQuery } from "@tanstack/react-query";
import { showDialog } from "../actions";
import type { MailAccount } from "../accounts.ts";
import type { Mailbox, Role, View } from "../api";
import { useNow } from "../calendar/shown";
import { sortFolders } from "../folders";
import { pickedTime } from "../format";
import { say, t } from "../i18n";
import { together } from "../later";
import { markAll } from "../markAll";
import { Lock } from "../parts";
import { mailboxPath, viewPath, views, type Place } from "../place.ts";
import { mailAccountsQuery, draftsQuery, laterQuery, mailboxesQuery, outboxQuery, preferencesQuery, viewsQuery } from "../queries";
import { navigate } from "../router";
import { stateOf } from "../rules.ts";
import { accountPath, rulesPath } from "../settings/areas.ts";
import { foldersOf, shareOfFolder, type MailShare } from "../shared.ts";
import { shareLabel } from "../sharing";
import { createStore } from "../store";
import { Dot } from "../ui/Dot";
import { FolderRow } from "../ui/FolderRow";
import { Icon } from "../ui/Icon";
import { IconButton } from "../ui/IconButton";
import { Menu, type MenuItem } from "../ui/Menu";
import { useShares } from "../useShares";
import { hasProblem, useStatuses } from "./Rail";

const storageKey = "scrinium.openFolders";

/** Which kinds of folders show their accounts. It stays on this device. */
const opened = createStore<View[]>(load());

function load(): View[] {
  try {
    const stored: unknown = JSON.parse(localStorage.getItem(storageKey) ?? "null");
    return Array.isArray(stored) ? views.filter((v) => stored.includes(v)) : ["inbox"];
  } catch {
    return ["inbox"]; // no storage, as in some private windows
  }
}

function toggle(view: View) {
  const now = opened.get();
  opened.set(now.includes(view) ? now.filter((v) => v !== view) : [...now, view]);
  try {
    localStorage.setItem(storageKey, JSON.stringify(opened.get()));
  } catch {
    // Only until the page is loaded again.
  }
}

/** Every kind of folder, of all accounts together, with an arrow that opens it per account. */
export function AllFolders({ place }: { place: Place }) {
  const accounts = useQuery(mailAccountsQuery).data ?? [];
  const summaries = useQuery(viewsQuery).data ?? [];
  const drafts = useQuery(draftsQuery).data?.length ?? 0;
  const open = opened.use();
  const mailboxes = useQuery(mailboxesQuery).data;
  const shares = useShares();
  const several = accounts.filter((a) => a.enabled).length + (summaries.find((s) => s.view === "inbox")?.shared?.length ?? 0) > 1;
  const list = place.list && "view" in place.list ? place.list : undefined;
  const enabled = new Set(accounts.filter((a) => a.enabled).map((a) => a.id));
  const inboxes = [
    ...(mailboxes ?? []).filter((b) => b.role === "inbox" && !b.shared && enabled.has(b.accountId)).map((b) => b.id),
    ...(summaries.find((s) => s.view === "inbox")?.shared ?? []).map((b) => b.mailboxId),
  ];

  const shown = views.filter((v) => summaries.some((s) => s.view === v) || v === "inbox" || (v === "drafts" && (drafts > 0 || place.path === "/drafts")));
  return (
    <>
      {shown.map((view) => {
        const summary = summaries.find((s) => s.view === view);
        // Those written here are not in any folder until they are copied there, so the
        // page with all of them opens, and not the folders. See "Drafts on the mail server".
        const path = view === "drafts" ? "/drafts" : viewPath(view);
        const count = view === "drafts" ? drafts : (summary?.unread ?? 0);
        const parts = several ? (summary?.accounts ?? []) : [];
        const shared = several ? (summary?.shared ?? []) : [];
        const canOpen = parts.length + shared.length > 0;
        const isOpen = open.includes(view) && canOpen;
        return (
          <div key={view}>
            <FolderRow
              name={t.views[view]}
              icon={view}
              tone={view}
              count={count}
              countKind={view === "inbox" ? "badge" : "quiet"}
              countLabel={view === "drafts" ? t.pages.draftCount({ n: count }) : t.pages.unread({ n: count })}
              current={place.path === path || (!isOpen && list?.view === view)}
              onSelect={() => navigate(path)}
              open={isOpen}
              onToggle={canOpen ? () => toggle(view) : undefined}
              menu={view !== "inbox" ? undefined : inboxes.length > 0 && summaries.length > 0 ? <InboxMenu name={t.views[view]} ids={inboxes} /> : null}
            />
            {isOpen &&
              parts.map((p) => {
                const account = accounts.find((a) => a.id === p.accountId);
                return (
                  account && (
                    <FolderRow
                      key={p.accountId}
                      name={account.name}
                      color={account.color}
                      count={p.unread}
                      countLabel={t.pages.unread({ n: p.unread })}
                      countKind={view === "inbox" ? "strong" : "quiet"}
                      depth={1}
                      current={place.path === viewPath(view, p.accountId)}
                      onSelect={() => navigate(viewPath(view, p.accountId))}
                    >
                      {account.readOnly && <Lock label={t.account.isReadOnly} />}
                    </FolderRow>
                  )
                );
              })}
            {isOpen &&
              shared.map((b) => {
                const share = shareOfFolder(b.mailboxId, mailboxes, shares);
                return (
                  share && (
                    <FolderRow
                      key={`s${b.mailboxId}`}
                      name={share.owner}
                      color={share.color}
                      count={b.unread}
                      countLabel={t.pages.unread({ n: b.unread })}
                      countKind="strong"
                      depth={1}
                      current={place.path === mailboxPath(b.mailboxId)}
                      onSelect={() => navigate(mailboxPath(b.mailboxId))}
                    >
                      <Shared label={shareLabel(share)} />
                    </FolderRow>
                  )
                );
              })}
          </div>
        );
      })}
      <LaterRow current={place.path === "/later"} />
      <OutboxRow current={place.path === "/outbox"} />
      <Problems accounts={accounts} />
      <Replies accounts={accounts} />
    </>
  );
}

/** Only there while something is put away, or waits for an answer. */
function LaterRow({ current }: { current: boolean }) {
  const { away = [], waiting = [] } = useQuery(laterQuery).data ?? {};
  const grouped = useQuery(preferencesQuery).data?.conversations ?? true;
  const count = together(away, grouped).length + waiting.length;
  if (count === 0 && !current) {
    return null;
  }
  return <FolderRow name={t.pages.later} icon="outbox" tone="folder" count={count} countKind="quiet" countLabel={t.putAway.count({ n: count })} current={current} onSelect={() => navigate("/later")} />;
}

/** Only there while something waits to be sent. */
function OutboxRow({ current }: { current: boolean }) {
  const outbox = useQuery(outboxQuery).data ?? [];
  if (outbox.length === 0 && !current) {
    return null;
  }
  const stuck = outbox.some((m) => m.state === "failed" || m.state === "unclear" || m.blocked);
  return (
    <FolderRow
      name={t.pages.outbox}
      icon="outbox"
      tone={stuck ? "danger" : "sent"}
      count={outbox.length}
      countKind={stuck ? "badge" : "quiet"}
      countLabel={(stuck ? t.pages.stuck : t.pages.waiting)({ n: outbox.length })}
      current={current}
      onSelect={() => navigate("/outbox")}
    />
  );
}

/** What keeps accounts from being synced. */
function Problems({ accounts }: { accounts: MailAccount[] }) {
  const statuses = useStatuses();
  const list = accounts.filter((a) => hasProblem(statuses.get(a.id)));
  if (list.length === 0) {
    return null;
  }
  return (
    <ul className="mt-3 border-t border-line pt-2">
      {list.map((a) => (
        <li key={a.id}>
          <Problem account={a} named />
        </li>
      ))}
    </ul>
  );
}

/** Leads to where it can be solved. */
function Problem({ account, named = false }: { account: MailAccount; named?: boolean }) {
  const status = useStatuses().get(account.id);
  if (!hasProblem(status)) {
    return null;
  }
  return (
    <button type="button" onClick={() => navigate(accountPath(account.id))} className="block min-h-11 w-full rounded-row px-2.5 py-1.5 text-left text-12 break-words text-danger hover:underline">
      {named && (
        <span className="mb-0.5 flex items-center gap-2 font-semibold">
          <Dot color={account.color} />
          <span className="truncate">{account.name}</span>
        </span>
      )}
      {say(status?.lastError)}
    </button>
  );
}

/** While someone gets a holiday reply, nobody should forget it. */
function Replies({ accounts, named = true }: { accounts: MailAccount[]; named?: boolean }) {
  const now = useNow();
  const list = accounts.filter((a) => a.enabled && stateOf(a.mail.autoReply, now) === "on");
  if (list.length === 0) {
    return null;
  }
  return (
    <ul className={named ? "mt-3 border-t border-line pt-2" : ""}>
      {list.map(({ id, color, name, mail: { autoReply } }) => (
        <li key={id}>
          <button type="button" data-away onClick={() => navigate(rulesPath(id))} className="block min-h-11 w-full rounded-row px-2.5 py-1.5 text-left text-12 break-words hover:underline">
            {named && (
              <span className="mb-0.5 flex items-center gap-2 font-semibold">
                <Dot color={color} />
                <span className="truncate">{name}</span>
              </span>
            )}
            {autoReply?.until ? t.away.noteUntil({ until: pickedTime(autoReply.until) }) : t.away.note}
          </button>
        </li>
      ))}
    </ul>
  );
}

const icons: Record<Exclude<Role, "">, "inbox" | "sent" | "drafts" | "trash" | "junk" | "archive" | "outbox"> = {
  inbox: "inbox", sent: "sent", drafts: "drafts", trash: "trash", junk: "junk", archive: "archive", later: "outbox",
};

/** The folders of one account, its own ones as a tree. */
export function AccountFolders({ account, place }: { account: MailAccount; place: Place }) {
  const mailboxes = useQuery(mailboxesQuery).data ?? [];
  const status = useStatuses().get(account.id);
  return (
    <section aria-label={account.name}>
      <h2 className="flex min-h-8 items-center gap-2 px-2.5 pb-1 text-12 font-semibold text-muted">
        <Dot color={account.color} />
        <span className="min-w-0 flex-1 truncate" title={account.mail.email}>
          {account.name}
        </span>
        {account.readOnly && <Lock label={t.account.isReadOnly} />}
        {status?.state === "syncing" && <span className="font-normal">{t.pages.syncing}</span>}
        {status?.state === "paused" && <span className="font-normal">{t.pages.paused}</span>}
      </h2>
      <Problem account={account} />
      <Replies accounts={[account]} named={false} />
      <Tree folders={mailboxes.filter((m) => m.accountId === account.id && !m.shared)} place={place} editable={!account.readOnly} />
      {!account.readOnly && <FolderRow name={t.folder.create} icon="add" tone="plain" onSelect={() => showDialog({ kind: "folder", accountId: account.id })} />}
    </section>
  );
}

/** The folders that someone else shares: all of an account, or a single one. */
export function SharedFolders({ share, place }: { share: MailShare; place: Place }) {
  const mailboxes = useQuery(mailboxesQuery).data;
  return (
    <section aria-label={shareLabel(share)}>
      <h2 className="flex min-h-8 items-center gap-2 px-2.5 pb-1 text-12 font-semibold text-muted">
        <Dot color={share.color} />
        <span className="min-w-0 flex-1 truncate" title={shareLabel(share)}>
          {share.mailboxId ? share.account : share.name}
        </span>
        {share.permission === "read" && <Lock label={t.sharing.permissions.read} />}
        {share.state === "paused" && <span className="font-normal">{t.pages.paused}</span>}
      </h2>
      <p className="px-2.5 pb-1.5 text-12 text-muted">{t.received.fromOwner({ owner: share.owner })}</p>
      {share.state === "stopped" && <p className="px-2.5 py-1.5 text-12 text-danger">{t.received.states.stopped({ owner: share.owner })}</p>}
      <Tree folders={foldersOf(share, mailboxes)} place={place} />
    </section>
  );
}

/** Marks what belongs to someone else. */
const Shared = ({ label }: { label: string }) => (
  <span title={label} className="shrink-0 text-muted">
    <Icon name="shared" size={14} label={label} />
  </span>
);

const markItem = (ids: number[]): MenuItem => ({ label: t.actions.markAll, icon: "check", onSelect: () => void markAll(ids) });

/** What can be done with the inboxes of all accounts together. */
function InboxMenu({ name, ids }: { name: string; ids: number[] }) {
  return (
    <Menu narrow items={[markItem(ids)]} label={t.folder.menu({ name })}>
      {(trigger) => <IconButton icon="more" label={t.folder.menu({ name })} iconSize={16} {...trigger} />}
    </Menu>
  );
}

/**
 * What can be done with a folder. One with a purpose stays as it is, but the trash and the junk folder can be emptied, and
 * the one for later renamed. Without editable, it can only be marked as read.
 */
function FolderMenu({ folder, name, editable }: { folder: Mailbox; name: string; editable: boolean }) {
  const edit: MenuItem = { label: t.folder.edit, icon: "drafts", onSelect: () => showDialog({ kind: "folder", accountId: folder.accountId, folder }) };
  const own: MenuItem[] = !editable
    ? []
    : folder.role === "later"
    ? [edit]
    : folder.role === "trash" || folder.role === "junk"
    ? [{ label: t.folder.empty, icon: "trash", tone: "danger", group: true, onSelect: () => showDialog({ kind: "emptyFolders", folders: [folder] }) }]
    : folder.role
    ? []
    : [
        edit,
        { label: t.sharing.share, icon: "shared", onSelect: () => showDialog({ kind: "share", target: { kind: "mailbox", id: folder.id, name } }) },
        { label: t.folder.deleteButton, icon: "trash", tone: "danger", group: true, onSelect: () => showDialog({ kind: "deleteFolder", folder }) },
      ];
  return (
    <Menu narrow items={[markItem([folder.id]), ...own]} label={t.folder.menu({ name })}>
      {(trigger) => <IconButton icon="more" label={t.folder.menu({ name })} iconSize={16} {...trigger} />}
    </Menu>
  );
}

function Tree({ folders, place, editable = false }: { folders: Mailbox[]; place: Place; editable?: boolean }) {
  return (
    <>
      {sortFolders(folders).map(({ mailbox, label, depth }) => (
        <FolderRow
          key={mailbox.id}
          name={label}
          icon={mailbox.role ? icons[mailbox.role] : "folder"}
          tone={mailbox.role && mailbox.role !== "later" ? mailbox.role : "folder"}
          depth={depth}
          count={mailbox.unread}
          countLabel={t.pages.unread({ n: mailbox.unread })}
          countKind={mailbox.role === "inbox" ? "badge" : "strong"}
          current={place.path === mailboxPath(mailbox.id)}
          onSelect={() => navigate(mailboxPath(mailbox.id))}
          menu={<FolderMenu folder={mailbox} name={label} editable={editable} />}
        />
      ))}
    </>
  );
}
