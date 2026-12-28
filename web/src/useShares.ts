import { useQuery } from "@tanstack/react-query";
import { forNewCollections } from "./accounts.ts";
import { calendarsQuery, davAccountsQuery, mailAccountsQuery, mailboxesQuery, receivedQuery } from "./queries";
import { mailShares, originOf, shareOfFolder, type MailShare } from "./shared.ts";
import type { List } from "./place.ts";

/** What others share with the user of their mail. */
export const useShares = () => mailShares(useQuery(receivedQuery).data);

/** The share whose folder is open. */
export function useChosenShare(list: List | undefined): MailShare | undefined {
  const mailboxes = useQuery(mailboxesQuery).data;
  return shareOfFolder(list && "mailbox" in list ? list.mailbox : undefined, mailboxes, useShares());
}

/** Finds whose mail a message is. */
export function useOrigin() {
  const accounts = useQuery(mailAccountsQuery).data;
  const shares = useShares();
  return (m: { accountId: number; mailboxId: number }) => originOf(m, accounts, shares);
}

/** The accounts that can get another calendar, list of tasks or address book. With an id, only this one. */
export const useForNew = (only?: number) => forNewCollections(useQuery(davAccountsQuery).data ?? []).filter((a) => only === undefined || a.id === only);
export const useCanCreate = () => useForNew().length > 0;

/**
 * Whether there can be calendars or address books: of one's own, or of others. Nobody needs an
 * account with calendars for what others share.
 */
export function useCollections(kind: "calendar" | "addressbook"): boolean {
  const own = useQuery(davAccountsQuery).data;
  const shared = useQuery(receivedQuery).data?.some((s) => s.kind === kind && !!s.collectionId);
  // Birthdays and calendars from an address need no server at all.
  const others = useQuery({ ...calendarsQuery, enabled: kind === "calendar" }).data;
  return !!own?.length || !!shared || (kind === "calendar" && !!others && others.calendars.length > 0);
}
