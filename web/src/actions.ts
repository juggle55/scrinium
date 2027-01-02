import { api, type Action, type ActionResult, type ActionResults, type AddressBook, type Calendar, type Contact, type ContactGroup, type Mailbox, type Message, type MessageDetail, type MessagePage, type Notice as EventNotice, type Remind, type Tag, type TaskList, type Template, type TemplateContent } from "./api";
import { folderLabel } from "./folders";
import { say, t } from "./i18n";
import { pickedTime } from "./format";
import { conversationKey, laterQuery, mailboxesQuery, tagsQuery, viewsQuery } from "./queries";
import { queryClient } from "./session";
import type { CodeToEnter } from "./SignInCode";
import type { ShareTarget } from "./sharing";
import { createStore } from "./store";

/** What an action needs to know about a message. */
export type Target = Pick<Message, "id" | "mailboxId" | "accountId" | "seen" | "seenOnServer" | "flagged" | "keywords">;

export type Notice = { key: number; text: string; failed: boolean; undo?: () => void; undoLabel?: string; /** Shows it for exactly this time. */ seconds?: number };

type Dialog =
  | { kind: "move"; messages: Target[]; onDone: () => void }
  | { kind: "archive"; messages: Target[] }
  /** Which tags messages have. */
  | { kind: "tags"; messages: Target[] }
  | { kind: "confirm"; title: string; text: string; button: string; run: () => void; onCancel?: () => void }
  | { kind: "choose"; title: string; options: { label: string; run: () => void }[]; onCancel?: () => void }
  /** Without a calendar, it creates one, in this account or in one that the user chooses. */
  | { kind: "calendar"; calendar?: Calendar; accountId?: number }
  /** The same for a list of tasks. */
  | { kind: "taskList"; list?: TaskList; accountId?: number }
  /** A calendar from an address. Without one, it subscribes to it. */
  | { kind: "subscription"; calendar?: Calendar }
  /** The same for an address book. */
  | { kind: "addressBook"; addressBook?: AddressBook; accountId?: number }
  /** Creates a group of contacts, or gives one another name. */
  | { kind: "group"; group?: ContactGroup }
  /** Who is in a group. */
  | { kind: "groupMembers"; group: ContactGroup }
  /** Which groups a contact is in. */
  | { kind: "groupsOf"; contact: Contact }
  /** Asks whether participants should be told. */
  | { kind: "notices"; notices: EventNotice[]; removing: boolean; /** Missing if nothing can be sent. */ onSend?: () => void; onSilent: () => void; onCancel?: () => void }
  /** Where a message comes from. */
  | { kind: "origin"; message: MessageDetail }
  /** Asks how to end a newsletter. */
  | { kind: "unsubscribe"; message: MessageDetail }
  /** Asks when to send a message. */
  | { kind: "sendLater"; onPick: (at: string) => void }
  /** Asks until when to put something away. */
  | { kind: "putAway"; onPick: (at: string) => void }
  /** Asks when to remind the user if nobody answers. */
  | { kind: "remindMe"; onPick: (remind: Remind) => void }
  /** Asks who is there, and then goes on. */
  | { kind: "identity"; run: () => void }
  /** Asks for the passphrase of the user's key, and then goes on. */
  | { kind: "passphrase"; run?: () => void }
  /** With whom to share something. */
  | { kind: "share"; target: ShareTarget }
  /** Asks for a template. */
  | { kind: "pickTemplate"; onPick: (template: Template) => void }
  /** Keeps a text as one. */
  | { kind: "saveTemplate"; content: Omit<TemplateContent, "name"> }
  /** Creates a folder, or changes one. onCreated goes on with the new one. */
  | { kind: "folder"; accountId: number; folder?: Mailbox; onCreated?: (id: number) => void }
  | { kind: "deleteFolder"; folder: Mailbox }
  /** Empties the trash or the junk folder, of one account or of several. */
  | { kind: "emptyFolders"; folders: Mailbox[] }
  /** Shows a code for signing in at a provider, and waits. */
  | ({ kind: "signInCode" } & CodeToEnter)
  | { kind: "shortcuts" };

/** What the server has not confirmed yet, or what the lists do not show yet. */
type Pending = { ids: Set<number>; hidden?: boolean; seen?: boolean; flagged?: boolean; /** Has it now, or has it no more. */ tag?: { keyword: string; on: boolean } };

type State = { pending: Pending[]; notice?: Notice; dialogs: Dialog[] };

const store = createStore<State>({ pending: [], dialogs: [] });
let lastKey = 0;

const update = (patch: Partial<State>) => store.set({ ...store.get(), ...patch });

export const useActionState = store.use;

export const showDialog = (dialog: Dialog) => update({ dialogs: [...store.get().dialogs, dialog] });
export const closeDialog = () => update({ dialogs: store.get().dialogs.slice(1) });
/** Closes it without an answer. */
export function cancelDialog() {
  const [dialog] = store.get().dialogs;
  closeDialog();
  if (dialog && "onCancel" in dialog) {
    dialog.onCancel?.();
  }
}
export const closeNotice = () => update({ notice: undefined });

/** Says what has happened, at the bottom of the page. */
export function notify(text: string, failed = false, undo?: () => void, undoLabel?: string, seconds?: number) {
  update({ notice: { key: ++lastKey, text, failed, undo, undoLabel, seconds } });
}

/**
 * For what takes a while, such as taking something back: says how it went, unless the user has done something else since and is told of
 * that, which may have its own "Undo". A failure is always said.
 */
export function notifyLater() {
  const before = lastKey;
  return (text: string, failed = false) => {
    if (failed || lastKey === before || !store.get().notice) {
      notify(text, failed);
    }
  };
}

/** Whether a notice offers to take something back that is about to be done. No other one should take its place. */
export const canTakeBack = () => !!store.get().notice?.seconds;

/** The messages as they will be once all pending actions are done. */
export function applyPending<T extends Target>(messages: T[], pending: Pending[]): T[] {
  if (pending.length === 0) {
    return messages;
  }
  return messages.flatMap((m) => {
    for (const p of pending) {
      if (!p.ids.has(m.id)) {
        continue;
      }
      if (p.hidden) {
        return [];
      }
      m = { ...m, seen: p.seen ?? m.seen, flagged: p.flagged ?? m.flagged, ...(p.tag && { keywords: [...(m.keywords ?? []).filter((k) => k !== p.tag!.keyword), ...(p.tag.on ? [p.tag.keyword] : [])] }) };
    }
    return [m];
  });
}

const maxIds = 1000; // the server's limit

type Options = { mailboxId?: number; allowExpunge?: boolean };
/** Messages, and the folder that they move to. */
type Part = { messages: Target[]; mailboxId?: number };

const effects: Record<Action, Omit<Pending, "ids">> = {
  seen: { seen: true },
  unseen: { seen: false },
  flag: { flagged: true },
  unflag: { flagged: false },
  tag: {}, // see tagMessages
  untag: {},
  move: { hidden: true },
  archive: { hidden: true },
  junk: { hidden: true },
  notJunk: { hidden: true },
  trash: { hidden: true },
  delete: { hidden: true },
};

const roleOf = (m: Target) => mailbox(m.mailboxId)?.role;
const mailbox = (id?: number) => queryClient.getQueryData(mailboxesQuery.queryKey)?.find((b) => b.id === id);

/** Shows the result at once and takes back what the server refuses. */
export async function act(messages: Target[], action: Action, options: Options = {}) {
  if (action === "archive" || action === "junk") {
    messages = messages.filter((m) => roleOf(m) !== action);
  } else if (action === "notJunk") {
    messages = messages.filter((m) => roleOf(m) === "junk");
  }
  if (messages.length > 0) {
    await actOn([{ messages, mailboxId: options.mailboxId }], action, options.allowExpunge);
  }
}

/** Moves messages to several folders, as one action: with one notice, and taken back together. */
export const moveEach = (parts: Part[]) => actOn(parts, "move");

async function actOn(parts: Part[], action: Action, allowExpunge?: boolean) {
  await carryOut(
    parts.map(({ messages, mailboxId }) => ({ messages, send: (ids) => api.messageActions({ ids, action, mailboxId, allowExpunge }) })),
    effects[action],
    (results, failure) => report(parts, action, results, failure),
  );
}

/** Adds stars, and says so: where the messages were dropped, they do not show. */
export async function star(messages: Target[]) {
  await carryOut([{ messages, send: (ids) => api.messageActions({ ids, action: "flag" }) }], effects.flag, (results, failure) => {
    const starred = messages.filter((m) => results.some((r) => r.id === m.id && r.ok));
    tell(messages, results, failure, starred.length > 0 ? t.actions.starred({ n: starred.length }) : undefined, () => void act(starred, "unflag"));
  });
}

/** Gives messages a tag, or takes it away. It is seen at once where they are, so it only says so if they were dropped on it. */
export async function tagMessages(messages: Target[], tag: Pick<Tag, "id" | "name" | "keyword">, on: boolean, dropped = false) {
  const others = messages.filter((m) => !!m.keywords?.includes(tag.keyword) !== on);
  if (others.length === 0) {
    return;
  }
  const send = (ids: number[]) => api.messageActions({ ids, action: on ? "tag" : "untag", tagId: tag.id });
  await carryOut([{ messages: others, send }], { tag: { keyword: tag.keyword, on } }, (results, failure) => {
    const done = others.filter((m) => results.some((r) => r.id === m.id && r.ok));
    const back = () => void tagMessages(done.map((m) => ({ ...m, keywords: [tag.keyword] })), tag, false);
    tell(others, results, failure, dropped && done.length > 0 ? t.tags.tagged({ n: done.length, name: tag.name }) : undefined, back);
  });
}

/** Whether a message is in the folder for later. */
export const isAway = (m: Target) => roleOf(m) === "later";

/** Puts messages away until a time, or gives those that are away another one. */
export async function putAway(messages: Target[], at: string) {
  const stay = messages.every(isAway);
  await carryOut([{ messages, send: (ids) => api.putAway({ ids, at }) }], stay ? {} : { hidden: true }, (results, failure) => {
    const n = results.filter((r) => r.ok).length;
    const time = pickedTime(at);
    tell(messages, results, failure, n > 0 ? (stay ? t.putAway.changed({ n, time }) : t.putAway.done({ n, time })) : undefined);
  });
}

type Sending = { messages: Target[]; send: (ids: number[]) => Promise<ActionResults> };

/** Shows an effect at once, asks the server in parts, and says how it went. */
async function carryOut(parts: Sending[], effect: Omit<Pending, "ids">, done: (results: ActionResult[], failure: string) => void) {
  const mine: Pending = { ids: new Set(parts.flatMap((p) => p.messages.map((m) => m.id))), ...effect };
  update({ pending: [...store.get().pending, mine], notice: undefined });

  const results: ActionResult[] = [];
  let failure = "";
  for (const { messages, send } of parts) {
    try {
      for (let i = 0; i < messages.length; i += maxIds) {
        const ids = messages.slice(i, i + maxIds).map((m) => m.id);
        results.push(...(await send(ids)).results);
      }
    } catch (err) {
      failure ||= (err as Error).message; // another account may still work
    }
  }
  const kept = { ...mine, ids: new Set(results.filter((r) => r.ok).map((r) => r.id)) };
  update({ pending: store.get().pending.map((p) => (p === mine ? kept : p)) });
  done(results, failure);
  await reloadFar(kept.ids);
  await reloadMail();
  await reloadFar(kept.ids, true);
  update({ pending: store.get().pending.filter((p) => p !== kept) });
}

/**
 * Loads the parts of long lists again that have some of these messages and are far from the screen, which nothing else does
 * before they come near it. Without that, they would show the messages as they were. It comes first, because the new length
 * of the list is reckoned with them. Then it comes once more, for the parts that were near the screen until now: the list has
 * moved on meanwhile.
 */
async function reloadFar(ids: ReadonlySet<number>, again = false) {
  const has = (page: MessagePage | undefined) => page?.messages.some((m) => ids.has(m.id) || m.conversation?.members.some((x) => ids.has(x.id)));
  const far = queryClient.getQueryCache().findAll({ queryKey: ["messages"] }).filter((q) => q.getObserversCount() > 0 && (again ? q.state.isInvalidated : !q.isActive()) && has(q.state.data as MessagePage | undefined));
  await Promise.all(far.map((q) => q.fetch())).catch(() => {}); // they still are loaded once they come near
}

/** Loads what is on screen again, even if the live connection is down. */
export async function reloadMail() {
  await Promise.all([
    queryClient.invalidateQueries({ queryKey: ["messages"] }),
    queryClient.invalidateQueries({ queryKey: conversationKey }),
    queryClient.invalidateQueries({ queryKey: mailboxesQuery.queryKey }),
    queryClient.invalidateQueries({ queryKey: viewsQuery.queryKey }),
    queryClient.invalidateQueries({ queryKey: tagsQuery.queryKey }),
    queryClient.invalidateQueries({ queryKey: laterQuery.queryKey }),
  ]).catch(() => {});
}

function report(parts: Part[], action: Action, results: ActionResult[], failure: string) {
  const messages = parts.flatMap((p) => p.messages);
  const withCode = (code: string) => {
    const ids = new Set(results.filter((r) => r.code === code).map((r) => r.id));
    return messages.filter((m) => ids.has(m.id));
  };

  // Things the user can decide, one question per account.
  const noArchive = withCode("noArchive");
  for (const accountId of new Set(noArchive.map((m) => m.accountId))) {
    showDialog({ kind: "archive", messages: noArchive.filter((m) => m.accountId === accountId) });
  }
  const others = withCode("othersDeleted");
  if (others.length > 0) {
    showDialog({
      kind: "confirm",
      title: t.actions.removeOthers,
      text: t.actions.removeOthersText({ reason: say(results.find((r) => r.code === "othersDeleted")?.error) }),
      button: t.actions.goOn,
      run: () => void actOn(parts.map((p) => ({ ...p, messages: p.messages.filter((m) => others.includes(m)) })).filter((p) => p.messages.length > 0), action, true),
    });
  }

  const count = results.filter((r) => r.ok).length;
  let text: string | undefined;
  if (count > 0 && effects[action].hidden) { // flags are visible in the list
    // The inboxes of several accounts have the same name.
    const names = new Set(parts.map((p) => mailbox(p.mailboxId)).map((box) => box && folderLabel(box)));
    const [folder] = names;
    const texts: Partial<Record<Action, string>> = {
      archive: t.actions.archived({ n: count }),
      junk: t.actions.junked({ n: count }),
      notJunk: t.actions.notJunked({ n: count }),
      trash: t.actions.trashed({ n: count }),
      delete: t.actions.deleted({ n: count }),
      move: folder && names.size === 1 ? t.actions.moved({ n: count, folder }) : t.actions.movedElsewhere({ n: count }),
    };
    text = texts[action];
  }
  tell(messages, results, failure, text);
}

/** Says what was done, if there is something to say, and what was not. What has moved can be moved back, and takeBack is for the rest. */
function tell(messages: Target[], results: ActionResult[], failure: string, text?: string, takeBack?: () => void) {
  const errors = results.filter((r) => !r.ok && !r.code);
  const failed = failure ? messages.length - results.length + errors.length : errors.length;
  const undoable = results.filter((r) => r.movedFrom);
  const parts = text ? [`${text}${failed > 0 ? "." : ""}`] : [];
  if (failed > 0) {
    parts.push(t.actions.notChanged({ n: failed, reason: failure || say(errors[0].error) }));
  }
  if (parts.length > 0) {
    notify(parts.join(" "), failed > 0, undoable.length > 0 ? () => void undo(undoable) : text ? takeBack : undefined);
  }
}

async function undo(results: ActionResult[]) {
  const tell = notifyLater();
  update({ notice: undefined });
  let failed = 0;
  let reason = "";
  for (const mailboxId of new Set(results.map((r) => r.movedFrom!))) {
    const ids = results.filter((r) => r.movedFrom === mailboxId).map((r) => r.id);
    for (let i = 0; i < ids.length; i += maxIds) {
      const part = ids.slice(i, i + maxIds);
      try {
        for (const r of (await api.messageActions({ ids: part, action: "move", mailboxId })).results) {
          if (!r.ok) {
            failed++;
            reason = say(r.error);
          }
        }
      } catch (err) {
        failed += part.length;
        reason = (err as Error).message;
      }
    }
  }
  await reloadMail();
  if (failed > 0) {
    tell(t.actions.notMovedBack({ n: failed, reason }), true);
  } else {
    tell(t.actions.movedBack({ n: results.length }));
  }
}

/**
 * Moves messages to the trash. Those that are there already are deleted for
 * good, after asking. onDone runs as soon as it is certain that they go.
 */
export function remove(messages: Target[], onDone: () => void) {
  if (messages.length > 0 && messages.every((m) => roleOf(m) === "trash")) {
    showDialog({
      kind: "confirm",
      title: t.actions.deleteForGood({ n: messages.length }),
      text: t.actions.noUndo,
      button: t.delete,
      run: () => {
        onDone();
        void act(messages, "delete");
      },
    });
    return;
  }
  onDone();
  void act(messages, "trash");
}
