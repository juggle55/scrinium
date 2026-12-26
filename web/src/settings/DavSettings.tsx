import { useEffect, useState, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type DAVStatus, type DAVAccount } from "../api";
import { fullDateTime } from "../format";
import { say, t } from "../i18n";
import { ConfirmRemoval, Failure, Marked } from "../parts";
import { leave } from "../router";
import { addressBooksQuery, calendarsQuery, davAccountQuery, forgetDav } from "../queries";
import { Button } from "../ui/Button";
import { errorBox } from "../ui/classes";
import { Dot } from "../ui/Dot";
import { Field, Input } from "../ui/Field";
import { Icon } from "../ui/Icon";
import { useAskFirst } from "../unsaved";
import { card, Section } from "./Section";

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
        onCancel={account.data.username ? () => leave(() => setEditing(false)) : undefined}
      />
    );
  } else {
    content = (
      <>
        {!account.data.configured && (
          <p className="text-muted">
            <Marked text={t.davLogin.notSetUp} />
          </p>
        )}
        {account.data.username && <Login account={account.data} onEdit={() => setEditing(true)} />}
      </>
    );
  }
  return (
    <Section title={t.davLogin.title}>{content}</Section>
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
  const saved = useAskFirst(username !== account.username || password !== "", t.davLogin.discardText);
  const save = useMutation({
    mutationFn: () => api.saveDAVAccount({ username, password }),
    onSuccess: (data) => {
      saved();
      forgetDav();
      queryClient.setQueryData(davAccountQuery.queryKey, data);
      onDone();
    },
  });

  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <p className="text-muted">{t.davLogin.note}</p>
      <div className="grid gap-4 @lg:grid-cols-2">
        <Field label={t.userName}>
          <Input required autoComplete="off" autoCapitalize="none" spellCheck={false} value={username} onChange={(e) => setUsername(e.target.value)} />
        </Field>
        <Field label={t.password}>
          <Input required type="password" autoComplete="new-password" value={password} onChange={(e) => setPassword(e.target.value)} />
        </Field>
      </div>
      {save.isError && (
        <p role="alert" className={errorBox}>
          {save.error.message}
        </p>
      )}
      <div className="flex justify-end gap-2">
        {onCancel && <Button onClick={onCancel}>{t.cancel}</Button>}
        <Button kind="main" type="submit" disabled={save.isPending}>
          {save.isPending ? t.login.loggingIn : t.login.logIn}
        </Button>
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
    <div className={card}>
      <div className="flex flex-wrap items-center gap-2">
        <p className="min-w-0 flex-1 truncate @max-lg:basis-full">
          {t.davLogin.loggedInAs} <span className="font-semibold">{account.username}</span>
        </p>
        {account.configured && <Button onClick={onEdit}>{t.davLogin.change}</Button>}
        <Button onClick={() => setConfirming(true)} disabled={confirming}>
          {t.davLogin.remove}
        </Button>
      </div>
      {account.needsPassword && account.configured && (
        <p className="mt-3 text-warning">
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
        {calendars.data?.calendars.filter((c) => !c.owner && !c.subscription && !c.birthdays).map((c) => (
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
        {books.data?.addressBooks.filter((b) => !b.owner).map((b) => (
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
      <h3 className="font-semibold">{title}</h3>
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
      {readOnly && <span className="shrink-0 text-12 text-muted">{t.davLogin.readOnly}</span>}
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
  const last = status.lastSuccess && t.davLogin.lastSynced({ time: fullDateTime(status.lastSuccess) });
  if (status.lastError) {
    return (
      <Failure className="mt-1">
        {say(status.lastError)} {status.state === "stopped" ? t.davLogin.changeToContinue : t.davLogin.willRetry}{" "}
        {last}
      </Failure>
    );
  }
  return <p className="mt-1 text-13 text-muted">{last || loading}</p>;
}
