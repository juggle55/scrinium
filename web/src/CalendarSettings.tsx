import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type CalendarStatus, type DAVAccount } from "./api";
import { fullDateTime } from "./format";
import { say, t } from "./i18n";
import { ConfirmRemoval, Failure, Labelled, Marked } from "./parts";
import { calendarsQuery, davAccountQuery, forgetCalendar } from "./queries";
import { errorBox, field, primaryButton, secondaryButton } from "./ui";

/** The login to the calendar server, and the calendars found there. */
export default function CalendarSettings() {
  const account = useQuery(davAccountQuery);
  const [editing, setEditing] = useState(false);

  let content;
  if (account.isError) {
    content = <p className={errorBox}>{t.calendarLogin.failed(account.error.message)}</p>;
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
            <Marked text={t.calendar.notSetUp} />
          </p>
        )}
        {account.data.username && <Login account={account.data} onEdit={() => setEditing(true)} />}
      </>
    );
  }
  return (
    <section className="space-y-2 pt-6">
      <h2 className="text-base font-semibold">{t.calendar.title}</h2>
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
      forgetCalendar();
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
      <p className="text-sm text-zinc-500">{t.calendarLogin.note}</p>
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
  // Each visit asks the server; what was loaded before is shown meanwhile.
  useEffect(() => {
    if (usable) {
      api.refreshCalendars().catch(() => {}); // the state tells what is wrong
    }
  }, [usable]);
  const remove = useMutation({
    mutationFn: api.deleteDAVAccount,
    onSuccess: () => {
      forgetCalendar();
      return queryClient.invalidateQueries({ queryKey: davAccountQuery.queryKey });
    },
  });
  const list = calendars.data?.calendars ?? [];
  const status = calendars.data?.status;

  return (
    <div className="rounded-md border border-zinc-200 p-3 dark:border-zinc-800">
      <div className="flex flex-wrap items-center gap-3">
        <p className="min-w-0 flex-1 truncate text-sm max-md:basis-full">
          {t.calendarLogin.loggedInAs} <span className="font-medium">{account.username}</span>
        </p>
        {account.configured && (
          <button type="button" onClick={onEdit} className={secondaryButton}>
            {t.calendarLogin.change}
          </button>
        )}
        <button type="button" onClick={() => setConfirming(true)} disabled={confirming} className={secondaryButton}>
          {t.calendarLogin.remove}
        </button>
      </div>
      {account.needsPassword && account.configured && (
        <p className="mt-2 text-sm text-amber-800 dark:text-amber-300">
          {t.passwordUnreadable} {t.calendarLogin.passwordAgain}
        </p>
      )}
      {calendars.isError && (
        <Failure className="mt-2">
          {t.calendarLogin.calendarsFailed(calendars.error.message)}
        </Failure>
      )}
      {usable && status && <SyncStatus status={status} />}
      {list.length > 0 && (
        <ul aria-label={t.calendar.calendars} className="mt-3 space-y-1">
          {list.map((c) => (
            <li key={c.id} className="flex items-center gap-2 text-sm">
              <span
                className="h-3 w-3 shrink-0 rounded-full border border-zinc-400"
                style={{ backgroundColor: c.color || undefined }}
              />
              <span className="min-w-0 truncate">{c.name}</span>
              {c.readOnly && <span className="shrink-0 text-xs text-zinc-500">{t.calendarLogin.readOnly}</span>}
              {c.unreadable > 0 && (
                <span className="shrink-0 text-xs text-amber-800 dark:text-amber-300">
                  {t.calendarLogin.unreadable(c.unreadable)}
                </span>
              )}
            </li>
          ))}
        </ul>
      )}
      {list.length === 0 && status?.state === "idle" && (
        <p className="mt-3 text-sm text-zinc-500">{t.calendarLogin.none}</p>
      )}
      {confirming && (
        <ConfirmRemoval button={t.calendarLogin.removeLogin} removal={remove} onKeep={() => setConfirming(false)}>
          {t.calendarLogin.reallyRemove}
        </ConfirmRemoval>
      )}
    </div>
  );
}

function SyncStatus({ status }: { status: CalendarStatus }) {
  const last = status.lastSuccess && t.calendarLogin.lastSynced(fullDateTime(status.lastSuccess));
  if (status.lastError) {
    return (
      <Failure className="mt-2">
        {say(status.lastError)} {status.state === "stopped" ? t.calendarLogin.changeToContinue : t.calendarLogin.willRetry}{" "}
        {last}
      </Failure>
    );
  }
  return <p className="mt-2 text-sm text-zinc-500">{last || t.calendarLogin.loading}</p>;
}
