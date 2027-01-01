import { useQuery } from "@tanstack/react-query";
import type { Account, AccountStatus } from "../api";
import { useStatuses } from "../frame/statuses";
import { withDAV } from "../accounts.ts";
import { accountsQuery, addressBooksQuery, calendarsQuery, endedSharesQuery, passkeysQuery } from "../queries";
import type { AreaId } from "./areas.ts";

/** Its address has no name yet, and the user has not said that this is right. */
export const nameless = (a: Account) => (a.readOnly ? undefined : a.mail?.senders.find((s) => s.main && s.needsName));

const withoutPassword = (a: Account) => (a.mail?.authMethod === "password" && !a.mail.hasPassword) || (!!a.dav && !a.dav.hasPassword);

/** Whether an account waits for the user. One that will be tried again does not. */
const accountWaits = (a: Account, status?: AccountStatus) => status?.state === "stopped" || withoutPassword(a) || !!a.mail?.needsSignIn || !!nameless(a);

/** The areas where the user has to do something. */
export function useAttention(): Set<AreaId> {
  const accounts = useQuery(accountsQuery).data ?? [];
  const statuses = useStatuses();
  const connected = withDAV(accounts).length > 0;
  const calendars = useQuery({ ...calendarsQuery, enabled: connected }).data;
  const books = useQuery({ ...addressBooksQuery, enabled: connected }).data;
  const ended = useQuery(endedSharesQuery).data ?? [];
  const passkeys = useQuery(passkeysQuery).data?.passkeys;
  const waiting: { [area in AreaId]?: boolean } = {
    accounts: ended.length > 0 || accounts.some((a) => accountWaits(a, statuses.get(a.id))) || [...(calendars?.statuses ?? []), ...(books?.statuses ?? [])].some((s) => s.state === "stopped"),
    security: passkeys?.some((p) => p.copied),
  };
  return new Set((Object.keys(waiting) as AreaId[]).filter((id) => waiting[id]));
}
