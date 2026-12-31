import { useQuery } from "@tanstack/react-query";
import { inAccount } from "../AccountSections";
import { showDialog } from "../actions";
import type { DropTarget } from "../drop.ts";
import { DropRow, OpeningRow } from "../DropRow";
import { buttonOf, pictureOf, type MailAccount } from "../accounts.ts";
import type { Mailbox, Role } from "../api";
import { useNow } from "../calendar/shown";
import { initials } from "../contacts/contacts.ts";
import { sortFolders } from "../folders";
import { pickedTime } from "../format";
import { say, t } from "../i18n";
import { together as grouping } from "../later";
import { markAll } from "../markAll";
import { Lock } from "../parts";
import { accountPath as inboxPath, mailboxPath, tagPath, together, viewPath, type Place } from "../place.ts";
import { mailAccountsQuery, draftsQuery, laterQuery, mailboxesQuery, outboxQuery, preferencesQuery, tagsQuery, viewsQuery } from "../queries";
import { navigate } from "../router";
import { stateOf } from "../rules.ts";
import { accountPath, rulesPath } from "../settings/areas.ts";
import { firstFolder, foldersOf, type MailShare } from "../shared.ts";
import { shareLabel } from "../sharing";
import { ColumnPart, type Fold } from "../ui/ColumnPart";
import { FolderRow } from "../ui/FolderRow";
import { IconButton } from "../ui/IconButton";
import { Menu, type MenuItem } from "../ui/Menu";
import { useShares } from "../useShares";
import { useOpenAccounts } from "./openAccounts";
import { hasProblem, useStatuses } from "./statuses";

type Props = { place: Place; /** The account whose folder is open, or 0. */ chosen: number; /** The same for what others share. */ share?: MailShare };

/** The mail in the column: every kind of folder of all accounts together, then each account, then what others share. */
export function Folders({ place, chosen, share }: Props) {
  const accounts = useQuery(mailAccountsQuery).data ?? [];
  const shares = useShares();
  const opened = useOpenAccounts(accounts[0] && String(accounts[0].id));
  return (
    <>
      <ColumnPart title={t.frame.allAccounts}>
        <Together place={place} accounts={accounts} />
      </ColumnPart>
      {accounts.length > 0 && (
        <ColumnPart title={t.frame.accounts}>
          {accounts.map((a) => (
            <AccountFolders key={a.id} account={a} place={place} chosen={a.id === chosen} fold={opened(String(a.id))} />
          ))}
        </ColumnPart>
      )}
      <TagRows place={place} />
      {shares.length > 0 && (
        <ColumnPart title={t.frame.shared}>
          {shares.map((s) => (
            <SharedFolders key={s.id} share={s} place={place} chosen={s.id === share?.id} fold={opened(`s${s.id}`)} />
          ))}
        </ColumnPart>
      )}
    </>
  );
}

function Together({ place, accounts }: { place: Place; accounts: MailAccount[] }) {
  const summaries = useQuery(viewsQuery).data ?? [];
  const drafts = useQuery(draftsQuery).data?.length ?? 0;
  const mailboxes = useQuery(mailboxesQuery).data;
  const list = place.list && "view" in place.list ? place.list : undefined;
  const enabled = new Set(accounts.filter((a) => a.enabled).map((a) => a.id));
  const inboxes = [
    ...(mailboxes ?? []).filter((b) => b.role === "inbox" && !b.shared && enabled.has(b.accountId)).map((b) => b.id),
    ...(summaries.find((s) => s.view === "inbox")?.shared ?? []).map((b) => b.mailboxId),
  ];
  const shown = together.filter((v) => summaries.some((s) => s.view === v) || v === "inbox" || (v === "drafts" && (drafts > 0 || place.path === "/drafts")));
  return (
    <>
      {shown.map((view) => {
        // Those written here are not in any folder until they are copied there, so the
        // page with all of them opens, and not the folders. See "Drafts on the mail server".
        const path = view === "drafts" ? "/drafts" : viewPath(view);
        const count = view === "drafts" ? drafts : (summaries.find((s) => s.view === view)?.unread ?? 0);
        return (
          <DropRow
            key={view}
            target={{ view }}
            name={t.views[view]}
            icon={view}
            tone={view}
            count={count}
            countKind={view === "inbox" ? "badge" : "quiet"}
            countLabel={view === "drafts" ? t.pages.draftCount({ n: count }) : t.pages.unread({ n: count })}
            // Also for the kind in a single account, which older links lead to.
            current={place.path === path || list?.view === view}
            onSelect={() => navigate(path)}
            menu={view === "inbox" && inboxes.length > 0 && summaries.length > 0 ? <InboxMenu name={t.views[view]} ids={inboxes} /> : null}
          />
        );
      })}
      <LaterRow current={place.path === "/later"} />
      <OutboxRow current={place.path === "/outbox"} />
    </>
  );
}

/** The tags, of all accounts together. Without any, there is nothing: the first one is made with a message, or in the settings. */
function TagRows({ place }: { place: Place }) {
  const tags = useQuery(tagsQuery).data?.tags ?? [];
  const chosen = place.list && "tag" in place.list ? place.list.tag : undefined;
  if (tags.length === 0) {
    return null;
  }
  return (
    <ColumnPart title={t.tags.title}>
      {tags.map((x) => (
        <DropRow
          key={x.id}
          target={{ tag: x }}
          name={x.name}
          color={x.color}
          count={x.unread}
          countKind="quiet"
          countLabel={t.pages.unread({ n: x.unread })}
          current={x.id === chosen}
          onSelect={() => navigate(tagPath(x.id))}
        />
      ))}
    </ColumnPart>
  );
}

const later: DropTarget = { later: true };

/** Only there while something is put away, or waits for an answer. */
function LaterRow({ current }: { current: boolean }) {
  const { away = [], waiting = [] } = useQuery(laterQuery).data ?? {};
  const grouped = useQuery(preferencesQuery).data?.conversations ?? true;
  const count = grouping(away, grouped).length + waiting.length;
  if (count === 0 && !current) {
    return null;
  }
  return <DropRow target={later} name={t.pages.later} icon="outbox" tone="folder" count={count} countKind="quiet" countLabel={t.putAway.count({ n: count })} current={current} onSelect={() => navigate("/later")} menu={null} />;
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
      menu={null}
    />
  );
}

const note = "block min-h-11 w-full rounded-row py-1.5 pr-2.5 pl-19 text-left text-12 break-words hover:underline max-md:min-h-12 max-md:pl-22";

/** What keeps an account from being synced. Leads to where it can be solved. */
function Problem({ account }: { account: MailAccount }) {
  const status = useStatuses().get(account.id);
  return hasProblem(status) ? (
    <button type="button" onClick={() => navigate(accountPath(account.id))} className={`${note} text-danger`}>
      {say(status?.lastError)}
    </button>
  ) : null;
}

/** While someone gets a holiday reply, nobody should forget it. */
function Reply({ account: { id, enabled, mail: { autoReply } } }: { account: MailAccount }) {
  const now = useNow();
  return enabled && stateOf(autoReply, now) === "on" ? (
    <button type="button" data-away onClick={() => navigate(rulesPath(id))} className={note}>
      {autoReply?.until ? t.away.noteUntil({ until: pickedTime(autoReply.until) }) : t.away.note}
    </button>
  ) : null;
}

const icons: Record<Exclude<Role, "">, "inbox" | "sent" | "drafts" | "trash" | "junk" | "archive" | "outbox"> = {
  inbox: "inbox", sent: "sent", drafts: "drafts", trash: "trash", junk: "junk", archive: "archive", later: "outbox",
};

const nameAndAddress = ({ name, mail: { email } }: MailAccount) => (name === email ? email : `${name}, ${email}`);

/** An account, and below it its folders, its own ones as a tree. */
function AccountFolders({ account, place, chosen, fold }: { account: MailAccount; place: Place; chosen: boolean; fold: Fold }) {
  const mailboxes = useQuery(mailboxesQuery).data;
  const status = useStatuses().get(account.id);
  const folders = (mailboxes ?? []).filter((m) => m.accountId === account.id && !m.shared);
  const unread = account.enabled ? (folders.find((m) => m.role === "inbox")?.unread ?? 0) : 0;
  return (
    <div role="group" aria-label={account.name}>
      <OpeningRow
        name={account.name}
        title={nameAndAddress(account)}
        {...buttonOf(account)}
        faint={!account.enabled}
        alert={hasProblem(status)}
        count={unread}
        countLabel={t.pages.unread({ n: unread })}
        current={chosen && !fold.open}
        onSelect={() => navigate(inboxPath(account.id, mailboxes))}
        toggleLabel={t.frame.foldersOf({ name: account.name })}
        {...fold}
      >
        {account.readOnly && <Lock label={t.account.isReadOnly} />}
        {!account.enabled ? <State>{t.pages.paused}</State> : status?.state === "syncing" && <State>{t.pages.syncing}</State>}
      </OpeningRow>
      <Problem account={account} />
      <Reply account={account} />
      {fold.open && (
        <>
          <Tree folders={folders} place={place} editable={!account.readOnly} />
          {!account.readOnly && <FolderRow name={t.folder.create} icon="add" tone="plain" depth={inAccount} onSelect={() => showDialog({ kind: "folder", accountId: account.id })} menu={null} />}
        </>
      )}
    </div>
  );
}

/** What someone else shares, and below it the folders: all of an account, or a single one. */
function SharedFolders({ share, place, chosen, fold }: { share: MailShare; place: Place; chosen: boolean; fold: Fold }) {
  const mailboxes = useQuery(mailboxesQuery).data;
  const folders = foldersOf(share, mailboxes);
  const first = firstFolder(share, mailboxes);
  const unread = share.state === "paused" ? 0 : (folders.find((m) => m.role === "inbox")?.unread ?? 0);
  return (
    <div role="group" aria-label={shareLabel(share)}>
      <OpeningRow
        name={shareLabel(share)}
        title={[shareLabel(share), share.mailboxId && share.account].filter(Boolean).join(", ")}
        initials={initials({ name: share.owner, firstName: "", lastName: "" })}
        symbol={share.icon}
        picture={pictureOf(share.accountId, share.picture)}
        color={share.color}
        shared
        faint={share.state === "paused"}
        alert={share.state === "stopped"}
        count={unread}
        countLabel={t.pages.unread({ n: unread })}
        current={chosen && !fold.open}
        onSelect={first && (() => navigate(mailboxPath(first.id)))}
        toggleLabel={t.frame.foldersOf({ name: shareLabel(share) })}
        {...fold}
      >
        {share.permission === "read" && <Lock label={t.sharing.permissions.read} />}
        {share.state === "paused" && <State>{t.pages.paused}</State>}
      </OpeningRow>
      {share.state === "stopped" && <p className="py-1.5 pr-2.5 pl-19 text-12 text-danger max-md:pl-22">{t.received.states.stopped({ owner: share.owner })}</p>}
      {fold.open && <Tree folders={folders} place={place} />}
    </div>
  );
}

const State = ({ children }: { children: string }) => <span className="shrink-0 text-12 font-normal text-muted">{children}</span>;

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
        <DropRow
          key={mailbox.id}
          target={{ mailbox: mailbox.id }}
          name={label}
          icon={mailbox.role ? icons[mailbox.role] : "folder"}
          tone={mailbox.role && mailbox.role !== "later" ? mailbox.role : "folder"}
          depth={depth + inAccount}
          count={mailbox.unread}
          countLabel={t.pages.unread({ n: mailbox.unread })}
          countKind="strong"
          current={place.path === mailboxPath(mailbox.id)}
          onSelect={() => navigate(mailboxPath(mailbox.id))}
          menu={<FolderMenu folder={mailbox} name={label} editable={editable} />}
        />
      ))}
    </>
  );
}
