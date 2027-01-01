import { useEffect, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import Origin from "./Origin";
import Passphrase from "./Passphrase";
import { act, closeDialog, closeNotice, showDialog, useActionState, type Notice, type Target } from "./actions";
import { api } from "./api";
import ConfirmIdentity from "./ConfirmIdentity";
import CalendarDialog from "./calendar/CalendarDialog";
import SubscriptionDialog from "./calendar/SubscriptionDialog";
import AddressBookDialog from "./contacts/AddressBookDialog";
import { GroupDialog, GroupMembers, GroupsOf } from "./contacts/GroupDialogs";
import { DeleteFolder, EmptyFolders, FolderDialog } from "./FolderDialogs";
import { sortFolders } from "./folders";
import { t } from "./i18n";
import { Buttons, Modal } from "./Modal";
import { PutAway, RemindMe, SendLater } from "./LaterDialogs";
import ShareDialog from "./ShareDialog";
import { TagDialog } from "./TagLine";
import SignInCode from "./SignInCode";
import { mailAccountsQuery, mailboxesQuery } from "./queries";
import { PickTemplate, SaveTemplate } from "./Templates";
import TaskListDialog from "./tasks/TaskListDialog";
import { calendarShortcuts, contactShortcuts, shortcuts, taskShortcuts } from "./shortcuts";
import { Button } from "./ui/Button";
import { errorBox, warningBox } from "./ui/classes";
import { Input } from "./ui/Field";
import { UnsubscribeDialog } from "./Unsubscribe";

const noticeTime = 8000;

/** Dialogs and notices, on top of every page. */
export default function Overlays() {
  const { dialogs, notice } = useActionState();
  const dialog = dialogs[0];
  return (
    <>
      <div role="status" className="pointer-events-none fixed inset-x-0 bottom-[calc(1.5rem+env(safe-area-inset-bottom))] z-20 max-md:bottom-[calc(5.25rem+env(safe-area-inset-bottom))] max-md:[body:has([data-floating])_&]:bottom-[calc(9.25rem+env(safe-area-inset-bottom))] flex justify-center px-4">
        {notice && <NoticeBox key={notice.key} notice={notice} />}
      </div>
      {dialog?.kind === "tags" && <TagDialog messages={dialog.messages} />}
      {dialog?.kind === "move" && <Move messages={dialog.messages} onDone={dialog.onDone} />}
      {dialog?.kind === "folder" && <FolderDialog accountId={dialog.accountId} folder={dialog.folder} onCreated={dialog.onCreated} />}
      {dialog?.kind === "deleteFolder" && <DeleteFolder folder={dialog.folder} />}
      {dialog?.kind === "emptyFolders" && <EmptyFolders folders={dialog.folders} />}
      {dialog?.kind === "archive" && <PickArchive messages={dialog.messages} />}
      {dialog?.kind === "confirm" && (
        <Modal title={dialog.title}>
          <p className="text-14">{dialog.text}</p>
          <Buttons>
            <Button
              kind="main"
              autoFocus
              onClick={() => {
                closeDialog();
                dialog.run();
              }}
            >
              {dialog.button}
            </Button>
          </Buttons>
        </Modal>
      )}
      {dialog?.kind === "choose" && (
        <Modal title={dialog.title}>
          <div className="flex flex-col gap-2">
            {dialog.options.map(({ label, run }, i) => (
              <Button
                key={label}
                autoFocus={i === 0}
                onClick={() => {
                  closeDialog();
                  run();
                }}
              >
                {label}
              </Button>
            ))}
          </div>
          <Buttons />
        </Modal>
      )}
      {dialog?.kind === "notices" && (
        <Modal title={dialog.removing && dialog.notices.some((n) => n.kind === "cancel") ? t.notices.removeTitle : t.notices.title}>
          <ul className="max-h-60 space-y-1 overflow-y-auto text-14">
            {dialog.notices.map((n) => (
              <li key={`${n.addr} ${n.kind}`} className="break-words">
                {n.name || n.addr} <span className="text-muted">· {t.notices.kinds[n.kind]}</span>
              </li>
            ))}
          </ul>
          {dialog.onSend ? (
            dialog.removing && <p className="mt-3 text-14 text-muted">{t.notices.noUndo}</p>
          ) : (
            <p className={`mt-3 ${warningBox}`}>{t.notices.onlySilent}</p>
          )}
          <div className="mt-4 flex flex-col gap-2">
            {([
              [(dialog.removing ? t.notices.removeAndSend : t.notices.send)({ n: dialog.notices.length }), dialog.onSend, "main"],
              [dialog.removing ? t.notices.removeSilently : t.notices.silent, dialog.onSilent, "plain"],
            ] as const).map(
              ([label, run, kind], i) =>
                run && (
                  <Button
                    key={label}
                    kind={kind}
                    autoFocus={i === 0 || !dialog.onSend}
                    onClick={() => {
                      closeDialog();
                      run();
                    }}
                  >
                    {label}
                  </Button>
                ),
            )}
          </div>
          <p className="mt-2 text-12 text-muted">{t.notices.silentNote}</p>
          <Buttons />
        </Modal>
      )}
      {dialog?.kind === "sendLater" && <SendLater onPick={dialog.onPick} />}
      {dialog?.kind === "putAway" && <PutAway onPick={dialog.onPick} />}
      {dialog?.kind === "remindMe" && <RemindMe onPick={dialog.onPick} />}
      {dialog?.kind === "share" && <ShareDialog target={dialog.target} />}
      {dialog?.kind === "identity" && <ConfirmIdentity run={dialog.run} />}
      {dialog?.kind === "passphrase" && <Passphrase run={dialog.run} />}
      {dialog?.kind === "origin" && <Origin message={dialog.message} />}
      {dialog?.kind === "unsubscribe" && dialog.message.unsubscribe && <UnsubscribeDialog message={dialog.message} newsletter={dialog.message.unsubscribe} />}
      {dialog?.kind === "pickTemplate" && <PickTemplate onPick={dialog.onPick} />}
      {dialog?.kind === "saveTemplate" && <SaveTemplate content={dialog.content} />}
      {dialog?.kind === "calendar" && <CalendarDialog calendar={dialog.calendar} accountId={dialog.accountId} />}
      {dialog?.kind === "taskList" && <TaskListDialog list={dialog.list} accountId={dialog.accountId} />}
      {dialog?.kind === "subscription" && <SubscriptionDialog calendar={dialog.calendar} />}
      {dialog?.kind === "addressBook" && <AddressBookDialog addressBook={dialog.addressBook} accountId={dialog.accountId} />}
      {dialog?.kind === "group" && <GroupDialog group={dialog.group} />}
      {dialog?.kind === "groupMembers" && <GroupMembers group={dialog.group} />}
      {dialog?.kind === "groupsOf" && <GroupsOf contact={dialog.contact} />}
      {dialog?.kind === "signInCode" && <SignInCode {...dialog} />}
      {dialog?.kind === "shortcuts" && (
        <Modal title={t.shortcuts.title}>
          <ShortcutList list={shortcuts} />
          <p className="text-12 text-muted">{t.shortcuts.note}</p>
          <h3 className="text-14 font-semibold">{t.shortcuts.inCalendar}</h3>
          <ShortcutList list={calendarShortcuts} />
          <h3 className="text-14 font-semibold">{t.shortcuts.inTasks}</h3>
          <ShortcutList list={taskShortcuts} />
          <h3 className="text-14 font-semibold">{t.shortcuts.inContacts}</h3>
          <ShortcutList list={contactShortcuts} />
          <Buttons close={t.close} />
        </Modal>
      )}
    </>
  );
}

function ShortcutList({ list }: { list: typeof shortcuts }) {
  return (
    <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5 text-14">
      {list.map(([keys, what]) => (
        <div key={keys} className="contents">
          <dt>
            <kbd className="rounded-[5px] border border-line-strong px-1.5 py-0.5 font-mono text-12">
              {keys}
            </kbd>
          </dt>
          <dd>{t.shortcuts.keys[what]}</dd>
        </div>
      ))}
    </dl>
  );
}

function NoticeBox({ notice }: { notice: Notice }) {
  const [held, setHeld] = useState(false); // while the mouse or the focus is on it
  useEffect(() => {
    if (!held || notice.seconds) {
      const timer = window.setTimeout(closeNotice, notice.seconds ? notice.seconds * 1000 : noticeTime);
      return () => window.clearTimeout(timer);
    }
  }, [notice.seconds ? 0 : held]);
  return (
    <div
      onMouseEnter={() => setHeld(true)}
      onMouseLeave={() => setHeld(false)}
      onFocus={() => setHeld(true)}
      onBlur={() => setHeld(false)}
      className={`pointer-events-auto flex max-w-xl items-center gap-4 rounded-control px-4 py-3 text-14 shadow-float ${
        notice.failed ? "bg-danger text-on-danger" : "bg-accent text-on-accent"
      }`}
    >
      <span className="min-w-0 break-words">{notice.text}</span>
      {notice.undo && (
        <button
          type="button"
          onClick={() => {
            closeNotice();
            notice.undo?.();
          }}
          className="shrink-0 font-semibold underline"
        >
          {notice.undoLabel ?? t.actions.undo}
        </button>
      )}
      <button type="button" aria-label={t.close} onClick={closeNotice} className="shrink-0">
        ×
      </button>
    </div>
  );
}

type FoldersProps = {
  messages: Target[];
  /** Leaves out the trash and others with a purpose. */
  ordinary?: boolean;
  disabled?: boolean;
  onPick: (id: number) => void;
};

/** The folders of the account the messages are in, except their own. */
function Folders({ messages, ordinary, disabled, onPick }: FoldersProps) {
  const mailboxes = useQuery(mailboxesQuery);
  const [filter, setFilter] = useState("");
  const { accountId, mailboxId } = messages[0];
  const folders = sortFolders(
    mailboxes.data?.filter((b) => b.accountId === accountId && b.id !== mailboxId && !b.onlyRead && !(ordinary && b.role)) ?? [],
  ).filter((f) => matches(f.label, f.mailbox.name, filter));
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        if (filter && folders.length > 0 && !disabled) {
          onPick(folders[0].mailbox.id);
        }
      }}
    >
      <Input
        aria-label={t.actions.findFolder}
        placeholder={t.actions.findFolder}
        autoFocus
        value={filter}
        onChange={(e) => setFilter(e.target.value)}
      />
      <ul className="mt-2 max-h-64 overflow-y-auto">
        {folders.map(({ mailbox, label, depth }) => (
          <li key={mailbox.id}>
            <button
              type="button"
              disabled={disabled}
              onClick={() => onPick(mailbox.id)}
              style={{ paddingLeft: `${0.75 + depth * 0.75}rem` }}
              className="min-h-11 w-full truncate rounded-control pr-3 text-left text-14 hover:bg-selected/50 max-md:min-h-12"
            >
              {label}
            </button>
          </li>
        ))}
        {folders.length === 0 && <li className="px-3 py-1.5 text-14 text-muted">{t.actions.noOtherFolder}</li>}
      </ul>
    </form>
  );
}

function matches(label: string, name: string, filter: string): boolean {
  const text = filter.trim().toLowerCase();
  return label.toLowerCase().includes(text) || name.toLowerCase().includes(text);
}

function Move({ messages, onDone }: { messages: Target[]; onDone: () => void }) {
  const { accountId } = messages[0];
  const mine = useQuery(mailAccountsQuery).data?.some((a) => a.id === accountId); // nobody creates folders for others
  const moveTo = (mailboxId: number) => {
    onDone();
    void act(messages, "move", { mailboxId });
  };
  return (
    <Modal title={t.actions.moveTo({ n: messages.length })}>
      <Folders
        messages={messages}
        onPick={(mailboxId) => {
          closeDialog();
          moveTo(mailboxId);
        }}
      />
      <Buttons>
        {mine && (
          <Button
            icon="add"
            className="order-first mr-auto"
            onClick={() => {
              closeDialog();
              showDialog({ kind: "folder", accountId, onCreated: moveTo });
            }}
          >
            {t.folder.create}
          </Button>
        )}
      </Buttons>
    </Modal>
  );
}

function PickArchive({ messages }: { messages: Target[] }) {
  const accounts = useQuery(mailAccountsQuery);
  const { accountId } = messages[0];
  const account = accounts.data?.find((a) => a.id === accountId);
  const pick = useMutation({
    mutationFn: (mailboxId?: number) => api.setArchive(accountId, { mailboxId }),
    onSuccess: () => {
      closeDialog();
      void act(messages, "archive");
    },
  });
  return (
    <Modal title={t.actions.whereArchive}>
      <p className="text-14">{account ? t.actions.noArchive({ account: account.name }) : t.actions.noArchiveHere}</p>
      <Folders ordinary messages={messages} disabled={pick.isPending} onPick={(id) => pick.mutate(id)} />
      {pick.isError && (
        <p role="alert" className={errorBox}>
          {pick.error.message}
        </p>
      )}
      <Buttons>
        <Button kind="main" disabled={pick.isPending} onClick={() => pick.mutate(undefined)}>
          {t.actions.createArchive}
        </Button>
      </Buttons>
    </Modal>
  );
}
