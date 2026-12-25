import { useQuery } from "@tanstack/react-query";
import { accountsQuery, mailboxesQuery, receivedQuery } from "./queries";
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
  const accounts = useQuery(accountsQuery).data;
  const shares = useShares();
  return (m: { accountId: number; mailboxId: number }) => originOf(m, accounts, shares);
}
