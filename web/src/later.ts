import { useQuery } from "@tanstack/react-query";
import { notify, reloadMail, showDialog } from "./actions";
import { api, type Account, type AwayMessage, type Mailbox, type Message, type MessageDetail, type Remind, type WaitingMessage } from "./api";
import { compose } from "./drafts";
import { fullDateTime, pickedTime, shortDate } from "./format";
import { t } from "./i18n";
import { laterQuery, mailboxesQuery, preferencesQuery } from "./queries";

/** What was put away at once: a message, or the newest one of a conversation. */
export type AwayEntry = AwayMessage & { members: AwayMessage[] };

/** Conversations are put away as a whole, so they are one line. They are in the order of the list. */
export function together(away: AwayMessage[], grouped: boolean): AwayEntry[] {
  const entries = new Map<string, AwayEntry>();
  for (const m of away) {
    const key = grouped && m.conversationId ? `${m.conversationId} ${m.mailboxId} ${m.dueAt ?? ""}` : `m${m.id}`;
    const entry = entries.get(key);
    if (entry) {
      entry.members.push(m);
    } else {
      entries.set(key, { ...m, members: [m] });
    }
  }
  return [...entries.values()];
}

export function useAway(): AwayEntry[] {
  const grouped = useQuery(preferencesQuery).data?.conversations ?? true;
  return together(useQuery(laterQuery).data?.away ?? [], grouped);
}

export const useWaiting = (id: number): WaitingMessage | undefined => useQuery(laterQuery).data?.waiting.find((m) => m.id === id);

/** What a list shows as the time of a message: when it comes back, when it came back, or when it arrived. */
export function useTimes() {
  const away = useQuery(laterQuery).data?.away;
  const mailboxes = useQuery(mailboxesQuery).data;
  return ({ id, mailboxId, receivedAt, returnedAt }: Message) => {
    if (away && mailboxes?.find((b) => b.id === mailboxId)?.role === "later") {
      const dueAt = away.find((m) => m.id === id)?.dueAt;
      return dueAt ? { time: pickedTime(dueAt), fullTime: t.putAway.comesBack({ time: fullDateTime(dueAt) }), dateTime: dueAt } : { time: t.putAway.noTime, fullTime: fullDateTime(receivedAt), dateTime: receivedAt };
    }
    if (returnedAt) {
      return { time: shortDate(returnedAt), fullTime: t.putAway.cameBack({ time: fullDateTime(returnedAt), date: fullDateTime(receivedAt) }), dateTime: returnedAt };
    }
    return { time: shortDate(receivedAt), fullTime: fullDateTime(receivedAt), dateTime: receivedAt };
  };
}

/** Whether the user has sent a message, from an account that can still send. */
export function isSent(m: MessageDetail, accounts: Account[] | undefined, mailboxes: Mailbox[] | undefined): boolean {
  const from = m.from[0]?.addr.toLowerCase();
  const role = mailboxes?.find((b) => b.id === m.mailboxId)?.role;
  return (
    !m.draft && role !== "drafts" && role !== "trash" && !!accounts?.some((a) => a.id === m.accountId && !a.readOnly) &&
    (role === "sent" || accounts.some((a) => a.mail?.senders.some((s) => s.address.toLowerCase() === from)))
  );
}

/** Does something about waiting, and says how it went. */
async function change(run: () => Promise<unknown>, done: string) {
  try {
    await run();
    notify(done);
  } catch (err) {
    notify((err as Error).message, true);
  }
  await reloadMail();
}

/** Asks when to remind the user if nobody answers a message that they have sent. */
export function askToRemind(id: number) {
  const onPick = ({ at, afterSeconds = 0 }: Remind) => {
    const time = at ?? new Date(Date.now() + afterSeconds * 1000).toISOString();
    void change(() => api.awaitAnswer(id, { at: time }), t.awaiting.set({ time: pickedTime(time) }));
  };
  showDialog({ kind: "remindMe", onPick });
}

export const stopWaiting = (id: number) => change(() => api.endAwait(id), t.awaiting.stopped);

/** Writes to the same people again. */
export const followUp = (id: number) => compose({ mode: "replyAll", messageId: id }).catch((err: Error) => notify(err.message, true));
