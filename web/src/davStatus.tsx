import { useQuery } from "@tanstack/react-query";
import type { DAVAccountStatus } from "./api";
import { say, t } from "./i18n";
import { accountPath } from "./settings/areas.ts";
import { accountsQuery, davAccountsQuery } from "./queries";
import { navigate } from "./router";
import { collectionLabel } from "./sharing";
import { warningBox } from "./ui/classes";

// Every account has its own state for calendars and one for contacts. Trouble with one says nothing about the others.

export const someSyncing = (statuses: DAVAccountStatus[] | undefined) => !!statuses?.some((s) => s.state === "syncing");

/**
 * The name of a calendar or an address book for a list with those of all accounts: with that of its account, if several have some.
 */
export function useCollectionLabel() {
  const accounts = useQuery(davAccountsQuery).data;
  return (c: Parameters<typeof collectionLabel>[0] & { accountId: number | null }): string => {
    const account = accounts && accounts.length > 1 && accounts.find((a) => a.id === c.accountId);
    return account ? t.collections.inAccount({ account: account.name, name: collectionLabel(c) }) : collectionLabel(c);
  };
}

type TroubleProps = { statuses: DAVAccountStatus[] | undefined; /** What is shown although it did not work. */ outdated: string; className: string };

/** What is wrong with the servers, one box for each account. */
export function DavTrouble({ statuses, outdated, className }: TroubleProps) {
  const accounts = useQuery(accountsQuery).data;
  return statuses
    ?.filter((s) => s.lastError)
    .map((s) => (
      <p key={s.accountId} role="status" className={`${warningBox} py-2 ${className}`}>
        {statuses.length > 1 && `${accounts?.find((a) => a.id === s.accountId)?.name ?? ""}: `}
        {say(s.lastError)} {outdated}{" "}
        {s.state === "stopped" && (
          <button type="button" onClick={() => navigate(accountPath(s.accountId))} className="underline">
            {t.openSettings}
          </button>
        )}
      </p>
    ));
}

/** Why nothing in an account can change now, if that is so. */
export function useLocked(accountId: number | null | undefined): string | undefined {
  const account = useQuery(davAccountsQuery).data?.find((a) => a.id === accountId);
  return account?.readOnly ? t.collections.accountReadOnly({ name: account.name }) : account?.enabled === false ? t.collections.accountPaused({ name: account.name }) : undefined;
}
