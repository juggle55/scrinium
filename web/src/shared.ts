// Mail that others share with the user. This file needs nothing of the browser.

import { pictureOf } from "./accounts.ts";
import type { Account, AccountIcon, CollectionOwner, Mailbox, ReceivedShare } from "./apiTypes.ts";

/** A share of mail. */
export type MailShare = ReceivedShare & { accountId: number };

/**
 * The shares of mail that have a button of their own: without those that the user hides, and
 * without a single folder if its whole account is there, too.
 */
export function mailShares(received: ReceivedShare[] | undefined): MailShare[] {
  const mail = (received ?? []).filter((s): s is MailShare => !!s.accountId && !s.hidden);
  return mail.filter((s) => !s.mailboxId || !mail.some((o) => !o.mailboxId && o.accountId === s.accountId));
}

type Placed = { accountId: number; mailboxId: number };

/** The share that a message or a folder comes from. Undefined for one's own. */
export const shareOf = (m: Placed, shares: MailShare[]) => shares.find((s) => s.accountId === m.accountId && (!s.mailboxId || s.mailboxId === m.mailboxId));

/** The same for a folder in the address. */
export function shareOfFolder(id: number | undefined, mailboxes: Mailbox[] | undefined, shares: MailShare[]): MailShare | undefined {
  const box = mailboxes?.find((m) => m.id === id && m.shared);
  return box && shareOf({ accountId: box.accountId, mailboxId: box.id }, shares);
}

export const foldersOf = (share: MailShare, mailboxes: Mailbox[] | undefined) =>
  (mailboxes ?? []).filter((m) => m.shared && m.accountId === share.accountId && (!share.mailboxId || m.id === share.mailboxId));

/** The folder that opens first. Undefined if an account has none yet. */
export function firstFolder(share: MailShare, mailboxes: Mailbox[] | undefined): Mailbox | undefined {
  const folders = foldersOf(share, mailboxes);
  return folders.find((m) => m.role === "inbox") ?? folders[0];
}

/** Whose mail it is, in the way that a list shows it. */
export type Origin = { name: string; color: string; icon?: AccountIcon; /** Where its picture is. */ picture?: string; shared?: MailShare };

export function originOf(m: Placed, accounts: Account[] | undefined, shares: MailShare[]): Origin | undefined {
  const account = accounts?.find((a) => a.id === m.accountId);
  if (account) {
    return { name: account.name, color: account.color, icon: account.icon, picture: pictureOf(account.id, account.picture) };
  }
  const shared = shareOf(m, shares);
  return shared && { name: shared.owner, color: shared.color, icon: shared.icon, picture: pictureOf(shared.accountId, shared.picture), shared };
}

/** What someone else shares, by whose it is: the owners in the order of the list. */
export function byOwner<T extends { owner?: CollectionOwner }>(items: T[]): { owner: CollectionOwner; items: T[] }[] {
  const groups = new Map<string, { owner: CollectionOwner; items: T[] }>();
  for (const item of items) {
    if (item.owner) {
      const group = groups.get(item.owner.name) ?? { owner: item.owner, items: [] };
      group.items.push(item);
      groups.set(item.owner.name, group);
    }
  }
  return [...groups.values()];
}

/** Where something can go that is in one of these now: only to those of the same user, and in the same account. */
export const sameAccount = <T extends { id: number; accountId: number | null; owner?: CollectionOwner }>(items: T[], id: number): T[] => {
  const now = items.find((x) => x.id === id);
  return items.filter((x) => x.owner?.name === now?.owner?.name && x.accountId === (now?.accountId ?? null));
};

/** What is unread in shared inboxes that notify, for the number on the icon. */
export function unreadOfShares(shares: MailShare[], mailboxes: Mailbox[]): number {
  const loud = shares.filter((s) => s.notify && s.state !== "paused");
  return mailboxes.reduce((sum, m) => (m.shared && m.role === "inbox" && shareOf({ accountId: m.accountId, mailboxId: m.id }, loud) ? sum + m.unread : sum), 0);
}
