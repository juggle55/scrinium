import { useQuery } from "@tanstack/react-query";
import type { Account, AccountStatus } from "../api";
import { useStatuses } from "../frame/Rail";
import { accountsQuery, addressBooksQuery, calendarsQuery, davAccountQuery, passkeysQuery } from "../queries";
import type { AreaId } from "./areas.ts";

/** Its address has no name yet, and the user has not said that this is right. */
export const nameless = (a: Account) => (a.readOnly ? undefined : a.senders.find((s) => s.main && s.needsName));

const withoutPassword = (a: Account) => a.authMethod === "password" && !a.hasPassword;

/** Whether an account waits for the user. One that will be tried again does not. */
const accountWaits = (a: Account, status?: AccountStatus) => status?.state === "stopped" || withoutPassword(a) || a.needsSignIn || !!nameless(a);

/** The areas where the user has to do something. */
export function useAttention(): Set<AreaId> {
  const accounts = useQuery(accountsQuery).data ?? [];
  const statuses = useStatuses();
  const login = useQuery(davAccountQuery).data;
  const connected = !!login?.configured && !!login.username;
  const calendars = useQuery({ ...calendarsQuery, enabled: connected }).data;
  const books = useQuery({ ...addressBooksQuery, enabled: connected }).data;
  const passkeys = useQuery(passkeysQuery).data?.passkeys;
  const waiting: { [area in AreaId]?: boolean } = {
    accounts: accounts.some((a) => accountWaits(a, statuses.get(a.id))),
    calendar: connected && (login.needsPassword || calendars?.status?.state === "stopped" || books?.status?.state === "stopped"),
    security: passkeys?.some((p) => p.copied),
  };
  return new Set((Object.keys(waiting) as AreaId[]).filter((id) => waiting[id]));
}
