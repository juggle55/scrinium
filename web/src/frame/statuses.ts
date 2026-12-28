import { useQueries, useQuery } from "@tanstack/react-query";
import type { AccountStatus } from "../api";
import { accountStatusQuery, mailAccountsQuery, viewsQuery } from "../queries";

/** What is unread in all inboxes. */
export const useUnread = () => useQuery(viewsQuery).data?.find((v) => v.view === "inbox")?.unread ?? 0;

/** The states of all accounts, by their id. */
export function useStatuses(): Map<number, AccountStatus> {
  const accounts = useQuery(mailAccountsQuery).data ?? [];
  const all = useQueries({ queries: accounts.map((a) => accountStatusQuery(a.id)) });
  return new Map(all.flatMap(({ data }) => (data ? [[data.accountId, data]] : [])));
}

/** Whether the user has to do something about an account, or wait. */
export const hasProblem = (status?: AccountStatus) => status?.state === "stopped" || status?.state === "retrying";
