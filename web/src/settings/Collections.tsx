import { useEffect, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import type { DAVAccount } from "../accounts.ts";
import { api, type DAVAccountStatus, type DAVStatus } from "../api";
import { fullDateTime } from "../format";
import { say, t } from "../i18n";
import { Failure } from "../parts";
import { addressBooksQuery, calendarsQuery, davAccountsQuery } from "../queries";
import { Button } from "../ui/Button";
import { Dot } from "../ui/Dot";
import { Icon } from "../ui/Icon";
import { accountPath } from "./areas.ts";
import { openBelow } from "./leave";
import { card, Section } from "./Section";

/** What the calendar servers have, by account, with what of it cannot be read. */
export default function Collections() {
  const accounts = useQuery(davAccountsQuery).data;
  // Each visit asks the servers; what was loaded before is shown meanwhile.
  const some = !!accounts?.length;
  useEffect(() => {
    if (some) {
      // The states tell what is wrong.
      api.refreshCalendars().catch(() => {});
      api.refreshAddressBooks().catch(() => {});
    }
  }, [some]);
  if (!accounts) {
    return null;
  }
  return (
    <Section title={t.collections.title} about={some ? undefined : t.collections.none}>
      {!some && (
        <Button kind="main" icon="add" onClick={() => openBelow(accountPath("new"))}>
          {t.settings.addAccount}
        </Button>
      )}
      {accounts.map((a) => (
        <InAccount key={a.id} account={a} />
      ))}
    </Section>
  );
}

function InAccount({ account }: { account: DAVAccount }) {
  const calendars = useQuery(calendarsQuery);
  const books = useQuery(addressBooksQuery);
  const usable = account.dav.hasPassword;
  const statusIn = (data?: { statuses: DAVAccountStatus[] }) => (usable ? data?.statuses.find((s) => s.accountId === account.id) : undefined);
  const booksStatus = statusIn(books.data);
  return (
    <section aria-label={account.name} className={card}>
      <h3 className="flex items-center gap-2 font-semibold">
        <Dot color={account.color} />
        <span className="min-w-0 truncate">{account.name}</span>
      </h3>
      {!usable && (
        <p className="mt-3 text-warning">
          {t.passwordUnreadable} {t.settings.passwordAgain}
        </p>
      )}
      <Group
        title={t.calendar.calendars}
        failed={calendars.isError && t.collections.calendarsFailed({ reason: calendars.error.message })}
        status={statusIn(calendars.data)}
        loading={t.collections.loadingCalendars}
        none={t.collections.noCalendars}
      >
        {calendars.data?.calendars
          .filter((c) => c.accountId === account.id)
          .map((c) => (
            <Collection key={c.id} name={c.name} exportUrl={api.exportCalendarUrl(c.id)} color={c.color} readOnly={c.readOnly} unreadable={c.unreadable > 0 && t.collections.unreadableEvents({ n: c.unreadable })} />
          ))}
      </Group>
      <Group
        title={t.collections.addressBooks}
        failed={books.isError && t.collections.addressBooksFailed({ reason: books.error.message })}
        // A refused login stops both. Once is enough to say so.
        status={booksStatus?.state === "stopped" ? undefined : booksStatus}
        loading={t.collections.loadingContacts}
        none={t.collections.noAddressBooks}
      >
        {books.data?.addressBooks
          .filter((b) => b.accountId === account.id)
          .map((b) => (
            <Collection
              key={b.id}
              name={b.name}
              exportUrl={api.exportAddressBookUrl(b.id)}
              content={t.collections.contacts({ n: b.contacts })}
              readOnly={b.readOnly}
              unreadable={b.unreadable > 0 && t.collections.unreadableContacts({ n: b.unreadable })}
            />
          ))}
      </Group>
    </section>
  );
}

/** All calendars or all address books, and the state of their sync. */
function Group({
  title,
  failed,
  status,
  loading,
  none,
  children,
}: {
  title: string;
  failed: string | false;
  status?: DAVStatus;
  loading: string;
  none: string;
  children?: ReactNode[];
}) {
  const empty = !children?.length;
  if (!failed && !status && empty) {
    return null;
  }
  return (
    <section aria-label={title} className="mt-4">
      <h4 className="font-semibold">{title}</h4>
      {failed && <Failure className="mt-1">{failed}</Failure>}
      {!empty && <ul className="mt-1">{children}</ul>}
      {empty && status?.state === "idle" && <p className="mt-1 text-13 text-muted">{none}</p>}
      {status && <SyncStatus status={status} loading={loading} />}
    </section>
  );
}

function Collection({
  name,
  exportUrl,
  color,
  content,
  readOnly,
  unreadable,
}: {
  name: string;
  exportUrl: string;
  color?: string;
  content?: string;
  readOnly: boolean;
  unreadable: string | false;
}) {
  return (
    <li className="flex min-h-11 items-center gap-2.5 max-md:min-h-12">
      {color !== undefined && <Dot color={color} size={10} />}
      <span className="min-w-0 truncate">{name}</span>
      {content && <span className="shrink-0 text-12 text-muted">{content}</span>}
      {readOnly && <span className="shrink-0 text-12 text-muted">{t.collections.readOnly}</span>}
      {unreadable && <span className="shrink-0 text-12 text-warning">{unreadable}</span>}
      <a
        href={exportUrl}
        download
        aria-label={t.transfer.saveNamed({ name })}
        title={t.transfer.saveOne}
        className="ml-auto flex size-11 shrink-0 items-center justify-center rounded-control text-icon hover:bg-selected/50 max-md:size-12"
      >
        <Icon name="download" size={18} />
      </a>
    </li>
  );
}

function SyncStatus({ status, loading }: { status: DAVStatus; loading: string }) {
  const last = status.lastSuccess && t.collections.lastSynced({ time: fullDateTime(status.lastSuccess) });
  if (status.lastError) {
    return (
      <Failure className="mt-1">
        {say(status.lastError)} {status.state === "stopped" ? t.collections.changeToContinue : t.collections.willRetry}{" "}
        {last}
      </Failure>
    );
  }
  return <p className="mt-1 text-13 text-muted">{status.state === "paused" ? t.settings.states.paused : last || loading}</p>;
}
