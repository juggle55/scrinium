import { useSyncExternalStore } from "react";
import { api, type Action, type ActionResult, type Mailbox, type Message } from "./api";
import { folderLabel } from "./folders";
import { mailboxesKey } from "./live";
import { queryClient } from "./session";

/** What an action needs to know about a message. */
export type Target = Pick<Message, "id" | "mailboxId" | "accountId" | "seen" | "flagged">;

export type Notice = { key: number; text: string; failed: boolean; undo?: () => void };

export type Dialog =
  | { kind: "move"; messages: Target[]; onDone: () => void }
  | { kind: "archive"; messages: Target[] }
  | { kind: "confirm"; title: string; text: string; button: string; run: () => void }
  | { kind: "shortcuts" };

/** What the server has not confirmed yet, or what the lists do not show yet. */
type Pending = { ids: Set<number>; hidden?: boolean; seen?: boolean; flagged?: boolean };

type State = { pending: Pending[]; notice?: Notice; dialogs: Dialog[] };

let state: State = { pending: [], dialogs: [] };
let lastKey = 0;
const listeners = new Set<() => void>();

function update(patch: Partial<State>) {
  state = { ...state, ...patch };
  listeners.forEach((l) => l());
}

export function useActionState(): State {
  return useSyncExternalStore(
    (l) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    () => state,
  );
}

export const showDialog = (dialog: Dialog) => update({ dialogs: [...state.dialogs, dialog] });
export const closeDialog = () => update({ dialogs: state.dialogs.slice(1) });
export const closeNotice = () => update({ notice: undefined });

function notify(text: string, failed = false, undo?: () => void) {
  update({ notice: { key: ++lastKey, text, failed, undo } });
}

/** The messages as they will be once all pending actions are done. */
export function applyPending(messages: Message[], pending: Pending[]): Message[] {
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
      m = { ...m, seen: p.seen ?? m.seen, flagged: p.flagged ?? m.flagged };
    }
    return [m];
  });
}

const maxIds = 1000; // the server's limit

type Options = { mailboxId?: number; allowExpunge?: boolean };

const effects: Record<Action, Omit<Pending, "ids">> = {
  seen: { seen: true },
  unseen: { seen: false },
  flag: { flagged: true },
  unflag: { flagged: false },
  move: { hidden: true },
  archive: { hidden: true },
  trash: { hidden: true },
  delete: { hidden: true },
};

const roleOf = (m: Target) => mailbox(m.mailboxId)?.role;
const mailbox = (id?: number) => queryClient.getQueryData<Mailbox[]>(mailboxesKey)?.find((b) => b.id === id);

/** Shows the result at once and takes back what the server refuses. */
export async function act(messages: Target[], action: Action, options: Options = {}) {
  if (action === "archive") {
    messages = messages.filter((m) => roleOf(m) !== "archive");
  }
  if (messages.length === 0) {
    return;
  }
  const mine: Pending = { ids: new Set(messages.map((m) => m.id)), ...effects[action] };
  update({ pending: [...state.pending, mine], notice: undefined });

  const results: ActionResult[] = [];
  let failure = "";
  try {
    for (let i = 0; i < messages.length; i += maxIds) {
      const ids = messages.slice(i, i + maxIds).map((m) => m.id);
      results.push(...(await api.act({ ids, action, ...options })));
    }
  } catch (err) {
    failure = (err as Error).message;
  }
  const done = new Set(results.filter((r) => r.ok).map((r) => r.id));
  const kept = { ...mine, ids: done };
  update({ pending: state.pending.map((p) => (p === mine ? kept : p)) });
  report(messages, action, options, results, failure);
  await reload();
  update({ pending: state.pending.filter((p) => p !== kept) });
}

/** Loads what is on screen again, even if the live connection is down. */
async function reload() {
  await Promise.all([
    queryClient.invalidateQueries({ queryKey: ["messages"] }),
    queryClient.invalidateQueries({ queryKey: mailboxesKey }),
  ]).catch(() => {});
}

const plural = (n: number) => (n === 1 ? "Message" : `${n} messages`);

function report(messages: Target[], action: Action, options: Options, results: ActionResult[], failure: string) {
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
      title: "Remove other messages, too?",
      text:
        `${results.find((r) => r.code === "othersDeleted")?.error} If you go on, those are deleted for good. ` +
        "Another mail program marked them, usually because you deleted them there.",
      button: "Go on",
      run: () => void act(others, action, { ...options, allowExpunge: true }),
    });
  }

  const errors = results.filter((r) => !r.ok && !r.code);
  const failed = failure ? messages.length - results.length + errors.length : errors.length;
  const count = results.filter((r) => r.ok).length;
  const undoable = results.filter((r) => r.movedFrom);
  const parts: string[] = [];
  if (count > 0 && effects[action].hidden) { // flags are visible in the list
    const target = mailbox(options.mailboxId);
    const what = {
      archive: "archived",
      trash: "moved to the trash",
      delete: "deleted",
      move: `moved to ${target ? folderLabel(target) : "another folder"}`,
    }[action as "archive"];
    parts.push(`${plural(count)} ${what}${failed > 0 ? "." : ""}`);
  }
  if (failed > 0) {
    parts.push(`${plural(failed)} not changed. ${failure || errors[0].error}`);
  }
  if (parts.length > 0) {
    notify(parts.join(" "), failed > 0, undoable.length > 0 ? () => void undo(undoable) : undefined);
  }
}

async function undo(results: ActionResult[]) {
  update({ notice: undefined });
  let failed = 0;
  let reason = "";
  for (const mailboxId of new Set(results.map((r) => r.movedFrom!))) {
    const ids = results.filter((r) => r.movedFrom === mailboxId).map((r) => r.id);
    for (let i = 0; i < ids.length; i += maxIds) {
      const part = ids.slice(i, i + maxIds);
      try {
        for (const r of await api.act({ ids: part, action: "move", mailboxId })) {
          if (!r.ok) {
            failed++;
            reason = r.error ?? "";
          }
        }
      } catch (err) {
        failed += part.length;
        reason = (err as Error).message;
      }
    }
  }
  await reload();
  if (failed > 0) {
    notify(`${plural(failed)} not moved back. ${reason}`, true);
  } else {
    notify(`${plural(results.length)} moved back`);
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
      title: messages.length === 1 ? "Delete this message for good?" : `Delete ${messages.length} messages for good?`,
      text: "This cannot be undone.",
      button: "Delete",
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
