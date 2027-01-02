import { useEffect, useRef, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { closeDialog, notify, notifyLater, reloadMail } from "./actions";
import { api, ApiError, type CreatedFolder, type FolderContents, type Mailbox } from "./api";
import { folderLabel, leafName, parentOf, possibleParents } from "./folders";
import { locale, say, t } from "./i18n";
import { Buttons, Modal } from "./Modal";
import { mailboxPath } from "./place.ts";
import { mailAccountsQuery, mailboxesQuery } from "./queries";
import { navigate } from "./router";
import { queryClient } from "./session";
import { Button } from "./ui/Button";
import { errorBox, warningBox } from "./ui/classes";
import { Field, Input, Select } from "./ui/Field";

/** Where a folder is now, if the server has no folder there that could be chosen. */
const asIs = "";

/** Creates a folder, or gives one another name or place. */
export function FolderDialog({ accountId, folder, onCreated }: { accountId: number; folder?: Mailbox; /** Goes on with the new one. */ onCreated?: (id: number) => void }) {
  const mailboxes = useQuery(mailboxesQuery).data?.filter((b) => b.accountId === accountId) ?? [];
  const before = { name: folder ? leafName(folder) : "", parent: folder ? String(parentOf(folder, mailboxes) ?? asIs) : "0" };
  const [name, setName] = useState(before.name);
  const [parent, setParent] = useState(before.parent);
  const parents = possibleParents(mailboxes, folder);
  const place = (parent: string) => (parent === asIs ? {} : { parentId: Number(parent) });
  const save = useMutation({
    mutationFn: async () => {
      if (folder) {
        // Rules on the mail server that name the folder can fail to follow.
        return { warning: say((await api.renameFolder(folder.id, { name, ...place(parent) })).warning) };
      }
      return { created: await api.createFolder(accountId, { name, ...place(parent) }) };
    },
    onSuccess: async ({ created, warning }: { created?: CreatedFolder; warning?: string }) => {
      closeDialog();
      await reloadMail();
      if (created && onCreated) {
        onCreated(created.id);
      } else if (created) {
        // One that has a purpose by its name stays.
        notify(t.folder.created({ name: name.trim() }), false, created.role ? undefined : () => void takeBack(() => api.deleteFolder(created.id)));
      } else if (warning) {
        notify(warning, true);
      } else if (folder) {
        const back = before.parent === asIs && parent !== asIs ? undefined : () => void takeBack(() => api.renameFolder(folder.id, { name: before.name, ...place(before.parent) }));
        notify(name.trim() === before.name ? t.folder.moved({ name: before.name }) : t.folder.renamed({ name: name.trim() }), false, back);
      }
    },
  });
  const unchanged = name.trim() === before.name && parent === before.parent;
  return (
    <Modal title={folder ? t.folder.change : t.folder.create}>
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          if (unchanged) {
            closeDialog();
          } else {
            save.mutate();
          }
        }}
      >
        <Field label={t.folder.name}>
          <Input required autoFocus maxLength={250} value={name} onChange={(e) => setName(e.target.value)} />
        </Field>
        {(parents.length > 0 || parent !== "0") && (
          <Field label={t.folder.inside}>
            <Select value={parent} onChange={(e) => setParent(e.target.value)}>
              {before.parent === asIs && <option value={asIs}>{t.folder.asIs}</option>}
              <option value="0">{t.folder.top}</option>
              {parents.map(({ mailbox }) => (
                <option key={mailbox.id} value={mailbox.id}>
                  {folderLabel(mailbox)}
                </option>
              ))}
            </Select>
          </Field>
        )}
        {save.isError && (
          <p role="alert" className={errorBox}>
            {save.error.message}
          </p>
        )}
        <Buttons>
          <Button type="submit" kind="main" disabled={save.isPending || !name.trim()}>
            {folder ? t.save : t.folder.createButton}
          </Button>
        </Buttons>
      </form>
    </Modal>
  );
}

async function takeBack(run: () => Promise<unknown>) {
  const tell = notifyLater();
  try {
    await run();
    tell(t.folder.undone);
  } catch (err) {
    tell((err as Error).message, true);
  }
  await reloadMail();
}

/** Asks the server again and again until no messages are left, and says how many there are. */
function useParts() {
  const stopped = useRef(false);
  const [left, setLeft] = useState<number>();
  useEffect(() => {
    stopped.current = false;
    return () => {
      stopped.current = true; // the dialog was closed
    };
  }, []);
  /** Returns false if the dialog was closed meanwhile. */
  async function run(step: () => Promise<{ left: number }>, others = 0): Promise<boolean> {
    let before = Infinity;
    for (let stuck = 0; ; ) {
      const { left } = await step();
      if (left === 0) {
        return true;
      }
      if (stopped.current) {
        return false;
      }
      setLeft(left + others);
      stuck = left < before ? 0 : stuck + 1;
      if (stuck === 3) {
        throw new Error(t.folder.stuck);
      }
      before = left;
    }
  }
  return { left, run };
}

function Progress({ left, all }: { left?: number; all: number }) {
  const done = Math.max(0, all - (left ?? all));
  return (
    <div className="space-y-2">
      <div role="progressbar" aria-label={t.folder.working} aria-valuemin={0} aria-valuemax={all} aria-valuenow={done} className="h-2 overflow-hidden rounded-full bg-selected">
        <div className="h-full bg-accent" style={{ width: `${all ? (100 * done) / all : 0}%` }} />
      </div>
      <p className="text-13 text-muted">{t.folder.progress({ done: done.toLocaleString(locale), all })}</p>
    </div>
  );
}

/** What the server has in folders. It is never kept, because it is what the user agrees to. */
const useContents = (folders: Mailbox[]) =>
  useQuery({
    queryKey: ["folderContents", folders.map((f) => f.id)],
    queryFn: () => Promise.all(folders.map(async (f): Promise<FolderContents & { id: number }> => ({ ...(await api.getFolderContents(f.id)), id: f.id }))),
    staleTime: Infinity, // while the question is open, it stays the same
    gcTime: 0,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  });

/** Deletes a folder with those inside, after its messages have gone to the trash. */
export function DeleteFolder({ folder }: { folder: Mailbox }) {
  const contents = useContents([folder]);
  const { left, run } = useParts();
  const c = contents.data?.[0];
  const name = leafName(folder);
  const remove = useMutation({
    mutationFn: () => run(() => api.deleteFolder(folder.id, { withMessages: true })),
    onSuccess: async (gone) => {
      if (gone) {
        closeDialog();
        leaveFolder(folder);
        notify(t.folder.deleted({ name }));
      }
    },
    onSettled: () => reloadMail(),
  });
  const error = contents.error ?? remove.error;
  return (
    <Modal title={t.folder.deleteTitle({ name })}>
      {contents.isPending && <p className="text-14 text-muted">{t.folder.looking}</p>}
      {c && !remove.isPending && (
        <div className="space-y-2 text-14">
          <p>
            {c.messages === 0 ? t.folder.isEmpty : c.keepsMessages ? t.folder.labelOnly({ n: c.messages }) : t.folder.toTrash({ n: c.messages })} {t.folder.noUndo}
          </p>
          {c.inside.length > 0 && <p className="break-words">{t.folder.withInside({ n: c.inside.length, names: c.inside.map((n) => n.split(folder.delimiter).join(" / ")).join(", ") })}</p>}
          {c.sharedWith.length > 0 && <p className={warningBox}>{t.folder.sharedWith({ names: c.sharedWith.join(", ") })}</p>}
        </div>
      )}
      {remove.isPending && <Progress left={left} all={c?.messages ?? 0} />}
      {error && (
        <p role="alert" className={errorBox}>
          {error.message}
        </p>
      )}
      <Buttons close={remove.isPending ? t.folder.stop : t.cancel}>
        {c && !remove.isPending && (
          <Button kind="danger" autoFocus onClick={() => remove.mutate()}>
            {t.folder.deleteButton}
          </Button>
        )}
      </Buttons>
    </Modal>
  );
}

/** Goes to the inbox if the folder that is gone is open, or one inside. */
function leaveFolder(folder: Mailbox) {
  const mailboxes = queryClient.getQueryData(mailboxesQuery.queryKey) ?? [];
  const open = Number(/^\/mailbox\/(\d+)/.exec(window.location.pathname)?.[1]);
  const shown = mailboxes.find((b) => b.id === open);
  if (shown && (shown.id === folder.id || (shown.accountId === folder.accountId && folder.delimiter && shown.name.startsWith(folder.name + folder.delimiter)))) {
    const inbox = mailboxes.find((b) => b.accountId === folder.accountId && b.role === "inbox");
    navigate(inbox ? mailboxPath(inbox.id) : "/", { replace: true });
  }
}

/** Empties the trash or the junk folder, of one account or of several. */
export function EmptyFolders({ folders }: { folders: Mailbox[] }) {
  const accounts = useQuery(mailAccountsQuery).data;
  const contents = useContents(folders);
  const { left, run } = useParts();
  const [refused, setRefused] = useState<number>(); // the folder with "othersDeleted"
  const allow = refused !== undefined;
  const role = folders[0].role === "junk" ? "junk" : "trash";
  const all = contents.data?.reduce((n, c) => n + c.messages, 0) ?? 0;
  const empty = useMutation({
    mutationFn: async (allowed?: number) => {
      const list = contents.data!.filter((c) => c.messages > 0);
      for (const [i, c] of list.entries()) {
        const later = list.slice(i + 1).reduce((n, x) => n + x.messages, 0);
        // Whoever has agreed for one folder has not seen what is in the next one.
        const allowExpunge = c.id === allowed;
        try {
          if (!(await run(() => api.emptyFolder(c.id, { uidValidity: c.uidValidity, uidNext: c.uidNext, allowExpunge }), later))) {
            return false;
          }
        } catch (err) {
          setRefused(err instanceof ApiError && err.code === "othersDeleted" ? c.id : undefined);
          throw err;
        }
      }
      return true;
    },
    onSuccess: (done) => {
      if (done) {
        closeDialog();
        notify(t.actions.deleted({ n: all }));
      }
    },
    onSettled: () => reloadMail(),
  });
  const error = contents.error ?? empty.error;
  return (
    <Modal title={t.folder.emptyTitle[role]}>
      {contents.isPending && <p className="text-14 text-muted">{t.folder.looking}</p>}
      {contents.data && !empty.isPending && !empty.isError && (
        <div className="space-y-2 text-14">
          <p>{all === 0 ? t.folder.nothing : `${t.folder.forGood({ n: all })} ${t.actions.noUndo}`}</p>
          {folders.length > 1 && all > 0 && (
            <ul className="text-muted">
              {contents.data.filter((c) => c.messages > 0).map((c) => (
                <li key={c.id}>{t.folder.ofAccount({ account: accounts?.find((a) => a.id === folders.find((f) => f.id === c.id)?.accountId)?.name ?? "", n: c.messages })}</li>
              ))}
            </ul>
          )}
        </div>
      )}
      {empty.isPending && <Progress left={left} all={all} />}
      {error && (
        <p role="alert" className={errorBox}>
          {allow ? t.actions.removeOthersText({ reason: error.message }) : error.message}
        </p>
      )}
      <Buttons close={empty.isPending ? t.folder.stop : all === 0 && contents.data ? t.close : t.cancel}>
        {all > 0 && !empty.isPending && (
          <Button kind="danger" autoFocus onClick={() => empty.mutate(refused)}>
            {allow ? t.actions.goOn : t.folder.empty}
          </Button>
        )}
      </Buttons>
    </Modal>
  );
}
