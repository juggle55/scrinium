import { useEffect, useState, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type DAVStatus, type DAVAccount } from "./api";
import { fullDateTime } from "./format";
import { say, t } from "./i18n";
import { ConfirmRemoval, Failure, Icon, Labelled, Marked } from "./parts";
import { addressBooksQuery, calendarsQuery, davAccountQuery, forgetDav } from "./queries";
import { errorBox, field, primaryButton, secondaryButton } from "./ui";

/** The login to the calendar and contacts server, and what is there. */
export default function DavSettings() {
  const account = useQuery(davAccountQuery);
  const [editing, setEditing] = useState(false);

  let content;
  if (account.isError) {
    content = <p className={errorBox}>{t.davLogin.failed({ reason: account.error.message })}</p>;
  } else if (!account.data) {
    return null;
  } else if (account.data.configured && (editing || !account.data.username)) {
    content = (
      <LoginForm
        account={account.data}
        onDone={() => setEditing(false)}
        onCancel={account.data.username ? () => setEditing(false) : undefined}
      />
    );
  } else {
    content = (
      <>
        {!account.data.configured && (
          <p className="text-sm text-zinc-500">
            <Marked text={t.davLogin.notSetUp} />
          </p>
        )}
        {account.data.username && <Login account={account.data} onEdit={() => setEditing(true)} />}
      </>
    );
  }
  return (
    <section className="space-y-2 pt-6">
      <h2 className="text-base font-semibold">{t.davLogin.title}</h2>
      {content}
    </section>
  );
}

function LoginForm({
  account,
  onDone,
  onCancel,
}: {
  account: DAVAccount;
  onDone: () => void;
  onCancel?: () => void;
}) {
  const queryClient = useQueryClient();
  const [username, setUsername] = useState(account.username);
  const [password, setPassword] = useState("");
  const save = useMutation({
    mutationFn: () => api.saveDAVAccount({ username, password }),
    onSuccess: (data) => {
      forgetDav();
      queryClient.setQueryData(davAccountQuery.queryKey, data);
      onDone();
    },
  });

  return (
    <form
      className="space-y-3"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <p className="text-sm text-zinc-500">{t.davLogin.note}</p>
      <Labelled label={t.userName}>
        <input
          required
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          value={username}
          onChange={(e) => setUsername(e.target.value)}
          className={field}
        />
      </Labelled>
      <Labelled label={t.password}>
        <input
          required
          type="password"
          autoComplete="new-password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          className={field}
        />
      </Labelled>
      {save.isError && (
        <p role="alert" className={errorBox}>
          {save.error.message}
        </p>
      )}
      <div className="flex gap-2">
        <button type="submit" disabled={save.isPending} className={primaryButton}>
          {save.isPending ? t.login.loggingIn : t.login.logIn}
        </button>
        {onCancel && (
          <button type="button" onClick={onCancel} className={secondaryButton}>
            {t.cancel}
          </button>
        )}
      </div>
    </form>
  );
}

function Login({ account, onEdit }: { account: DAVAccount; onEdit: () => void }) {
  const queryClient = useQueryClient();
  const [confirming, setConfirming] = useState(false);
  const usable = account.configured && !account.needsPassword;
  const calendars = useQuery(calendarsQuery);
  const books = useQuery(addressBooksQuery);
  // Each visit asks the server; what was loaded before is shown meanwhile.
  useEffect(() => {
    if (usable) {
      // The states tell what is wrong.
      api.refreshCalendars().catch(() => {});
      api.refreshAddressBooks().catch(() => {});
    }
  }, [usable]);
  const remove = useMutation({
    mutationFn: api.deleteDAVAccount,
    onSuccess: () => {
      forgetDav();
      return queryClient.invalidateQueries({ queryKey: davAccountQuery.queryKey });
    },
  });

  return (
    <div className="rounded-md border border-zinc-200 p-3 dark:border-zinc-800">
      <div className="flex flex-wrap items-center gap-3">
        <p className="min-w-0 flex-1 truncate text-sm max-md:basis-full">
          {t.davLogin.loggedInAs} <span className="font-medium">{account.username}</span>
        </p>
        {account.configured && (
          <button type="button" onClick={onEdit} className={secondaryButton}>
            {t.davLogin.change}
          </button>
        )}
        <button type="button" onClick={() => setConfirming(true)} disabled={confirming} className={secondaryButton}>
          {t.davLogin.remove}
        </button>
      </div>
      {account.needsPassword && account.configured && (
        <p className="mt-2 text-sm text-amber-800 dark:text-amber-300">
          {t.passwordUnreadable} {t.davLogin.passwordAgain}
        </p>
      )}
      <Collections
        title={t.calendar.calendars}
        failed={calendars.isError && t.davLogin.calendarsFailed({ reason: calendars.error.message })}
        status={usable ? calendars.data?.status : null}
        loading={t.davLogin.loadingCalendars}
        none={t.davLogin.noCalendars}
      >
        {calendars.data?.calendars.map((c) => (
          <Collection
            key={c.id}
            name={c.name}
            exportUrl={api.exportCalendarUrl(c.id)}
            color={c.color}
            readOnly={c.readOnly}
            unreadable={c.unreadable > 0 && t.davLogin.unreadableEvents({ n: c.unreadable })}
          />
        ))}
      </Collections>
      <Collections
        title={t.davLogin.addressBooks}
        failed={books.isError && t.davLogin.addressBooksFailed({ reason: books.error.message })}
        // A refused login stops both. Once is enough to say so.
        status={usable && books.data?.status?.state !== "stopped" ? books.data?.status : null}
        loading={t.davLogin.loadingContacts}
        none={t.davLogin.noAddressBooks}
      >
        {books.data?.addressBooks.map((b) => (
          <Collection
            key={b.id}
            name={b.name}
            exportUrl={api.exportAddressBookUrl(b.id)}
            content={t.davLogin.contacts({ n: b.contacts })}
            readOnly={b.readOnly}
            unreadable={b.unreadable > 0 && t.davLogin.unreadableContacts({ n: b.unreadable })}
          />
        ))}
      </Collections>
      {confirming && (
        <ConfirmRemoval button={t.davLogin.removeLogin} removal={remove} onKeep={() => setConfirming(false)}>
          {t.davLogin.reallyRemove}
        </ConfirmRemoval>
      )}
    </div>
  );
}

/** All calendars or all address books, and the state of their sync. */
function Collections({
  title,
  failed,
  status,
  loading,
  none,
  children,
}: {
  title: string;
  failed: string | false;
  status?: DAVStatus | null;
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
      <h3 className="text-sm font-medium">{title}</h3>
      {failed && <Failure className="mt-1">{failed}</Failure>}
      {!empty && <ul className="mt-1 space-y-1">{children}</ul>}
      {empty && status?.state === "idle" && <p className="mt-1 text-sm text-zinc-500">{none}</p>}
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
    <li className="flex items-center gap-2 text-sm">
      {color !== undefined && (
        <span
          className="h-3 w-3 shrink-0 rounded-full border border-zinc-400"
          style={{ backgroundColor: color || undefined }}
        />
      )}
      <span className="min-w-0 truncate">{name}</span>
      {content && <span className="shrink-0 text-xs text-zinc-500">{content}</span>}
      {readOnly && <span className="shrink-0 text-xs text-zinc-500">{t.davLogin.readOnly}</span>}
      {unreadable && <span className="shrink-0 text-xs text-amber-800 dark:text-amber-300">{unreadable}</span>}
      <a
        href={exportUrl}
        download
        aria-label={t.transfer.saveNamed({ name })}
        title={t.transfer.saveOne}
        className="ml-auto shrink-0 rounded-md p-1.5 text-zinc-500 hover:bg-zinc-200 hover:text-zinc-900 dark:hover:bg-zinc-700 dark:hover:text-zinc-100"
      >
        <Icon path="M12 4v11M7 10l5 5 5-5M5 20h14" className="h-4 w-4" />
      </a>
    </li>
  );
}

function SyncStatus({ status, loading }: { status: DAVStatus; loading: string }) {
  const last = status.lastSuccess && t.davLogin.lastSynced({ time: fullDateTime(status.lastSuccess) });
  if (status.lastError) {
    return (
      <Failure className="mt-1">
        {say(status.lastError)} {status.state === "stopped" ? t.davLogin.changeToContinue : t.davLogin.willRetry}{" "}
        {last}
      </Failure>
    );
  }
  return <p className="mt-1 text-sm text-zinc-500">{last || loading}</p>;
}
