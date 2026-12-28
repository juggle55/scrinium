import { useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { letterOf } from "./accounts.ts";
import type { CollectionOwner, DAVAccountStatus } from "./api";
import { useFold, type FoldKind } from "./closedLists";
import { initials } from "./contacts/contacts.ts";
import { t } from "./i18n";
import { Lock } from "./parts";
import { davAccountsQuery } from "./queries";
import { byOwner } from "./shared.ts";
import { AccountRow } from "./ui/AccountRow";
import { errorText } from "./ui/classes";
import { ColumnPart } from "./ui/ColumnPart";
import { IconButton } from "./ui/IconButton";
import { useForNew } from "./useShares";

type Item = { id: number; accountId: number | null; owner?: CollectionOwner };

type Props<T extends Item> = {
  kind: FoldKind;
  /** All of them: one's own, and what others share. Those without either are left out. */
  items: T[];
  statuses?: DAVAccountStatus[];
  /** What shows below the account or the owner. */
  row: (item: T) => ReactNode;
  /** Adds one to an account. */
  create: { label: string; run: (accountId: number) => void };
  /** A number for the row of an account or an owner. */
  count?: { of: (items: T[]) => number; label: (n: number) => string };
  /** Between one's own accounts and what others share. */
  children?: ReactNode;
};

/** How far what is in an account is to the right: below its name. In steps of FolderRow. */
export const inAccount = 2.5;

/** The calendars, lists of tasks or address books in the column: by account, and then by who shares them. */
export function AccountSections<T extends Item>({ kind, items, statuses, row, create, count, children }: Props<T>) {
  const accounts = useQuery(davAccountsQuery).data ?? [];
  const canCreate = new Set(useForNew().map((a) => a.id));
  const fold = useFold(kind);
  // Also those without any, or nobody could create the first one there.
  const shown = accounts.map((account) => ({ account, own: items.filter((i) => i.accountId === account.id) })).filter(({ account, own }) => own.length > 0 || canCreate.has(account.id));
  const counted = (of: T[]) => count && { count: count.of(of), countLabel: count.label(count.of(of)), countKind: "quiet" as const };
  return (
    <>
      {shown.length > 0 && (
        <ColumnPart title={t.frame.accounts}>
          {shown.map(({ account: a, own }) => {
            const { open, onToggle } = fold({ account: a.id });
            return (
              <div key={a.id} role="group" aria-label={a.name}>
                <AccountRow
                  name={a.name}
                  title={a.name}
                  initials={letterOf(a)}
                  color={a.color}
                  faint={!a.enabled}
                  // The page says what is wrong, for each account.
                  alert={!!statuses?.find((s) => s.accountId === a.id)?.lastError}
                  open={open}
                  onToggle={onToggle}
                  {...counted(own)}
                  action={canCreate.has(a.id) && <IconButton icon="add" iconSize={18} tone="plain" label={t.collections.createIn({ what: create.label, account: a.name })} onClick={() => create.run(a.id)} />}
                >
                  {a.readOnly && <Lock label={t.account.isReadOnly} />}
                  {!a.enabled && <span className="shrink-0 text-12 font-normal text-muted">{t.pages.paused}</span>}
                </AccountRow>
                {open && own.map(row)}
              </div>
            );
          })}
        </ColumnPart>
      )}
      {children}
      <Shared items={items} row={row} counted={counted} fold={fold} />
    </>
  );
}

function Shared<T extends Item>({ items, row, counted, fold }: Pick<Props<T>, "items" | "row"> & { counted: (of: T[]) => object | undefined; fold: ReturnType<typeof useFold> }) {
  const owners = byOwner(items);
  return (
    owners.length > 0 && (
      <ColumnPart title={t.frame.shared}>
        {owners.map(({ owner, items }) => {
          const { open, onToggle } = fold({ owner: owner.name });
          return (
            <div key={owner.name} role="group" aria-label={t.received.fromOwner({ owner: owner.name })}>
              <AccountRow
                name={owner.name}
                title={t.received.fromOwner({ owner: owner.name })}
                initials={initials({ name: owner.name, firstName: "", lastName: "" })}
                shared
                alert={owner.stopped}
                open={open}
                onToggle={onToggle}
                {...counted(items)}
              />
              {owner.stopped && <p className={`py-1.5 pr-2.5 pl-19 text-12 max-md:pl-22 ${errorText}`}>{t.received.states.stoppedDav({ owner: owner.name })}</p>}
              {open && items.map(row)}
            </div>
          );
        })}
      </ColumnPart>
    )
  );
}
