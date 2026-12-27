// What can be done with the mail accounts. This file needs nothing of the browser.

import type { Account, Mailbox, Message, Sender } from "./apiTypes.ts";

/** Whether nothing can change in the account of a message, or be sent from it. */
export const isReadOnly = (m: { accountId: number }, accounts: Account[] | undefined): boolean => !!accounts?.find((a) => a.id === m.accountId)?.readOnly;

type Concerned = Pick<Message, "accountId" | "seen" | "seenOnServer"> & { mailboxId?: number };

/**
 * What keeps an action from doing anything with these messages: a key of t.actions, or undefined if it is possible with
 * some of them. toggleSeen is for marking them as read or unread, which Scrinium can remember by itself.
 */
export function obstacle(messages: Concerned[], accounts: Account[] | undefined, toggleSeen = false, mailboxes?: Mailbox[]): "readOnly" | "sharedToRead" | "readElsewhere" | undefined {
  // What others share says it for each folder.
  const sharedToRead = (m: Concerned) => !!mailboxes?.find((b) => b.id === m.mailboxId)?.onlyRead;
  if (messages.length === 0 || messages.some((m) => !isReadOnly(m, accounts) && !sharedToRead(m))) {
    return undefined;
  }
  if (!toggleSeen) {
    return messages.every(sharedToRead) ? "sharedToRead" : "readOnly";
  }
  return messages.some((m) => !m.seen || !m.seenOnServer) ? undefined : "readElsewhere";
}

/** Whether messages can be put away until later, or get another time: only one's own, and nothing that is thrown away or not sent yet. */
export function canPutAway(messages: Concerned[], accounts: Account[] | undefined, mailboxes: Mailbox[] | undefined): boolean {
  return messages.every((m) => {
    const role = mailboxes?.find((b) => b.id === m.mailboxId)?.role;
    return role !== "drafts" && role !== "junk" && role !== "trash" && accounts?.some((a) => a.id === m.accountId && !a.readOnly);
  });
}

/**
 * The addresses to choose from: those of accounts in use, and the one a draft already has. Nothing can be sent from a
 * read-only account.
 */
export const possibleSenders = (accounts: Account[] | undefined, current: number): (Sender & { accountId: number })[] =>
  (accounts ?? []).filter((a) => !a.readOnly).flatMap((a) =>
    a.senders.filter((s) => a.enabled || s.id === current).map((s) => ({ ...s, accountId: a.id })),
  );

/** How the field "From" shows an address. */
export const senderLabel = ({ name, address }: Sender) => (name ? `${name} <${address}>` : address);

/** The account to send from if nothing else decides: the first one in use. The server decides in the same way for answers. */
export function defaultSender(accounts?: Account[]): number | undefined {
  const usable = accounts?.filter((a) => !a.readOnly);
  return (usable?.find((a) => a.enabled) ?? usable?.[0])?.id;
}
