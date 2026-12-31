import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { isReadOnly } from "./accounts.ts";
import { api, type OutboxItem } from "./api";
import { showDialog } from "./actions";
import { compose, openDraft } from "./drafts";
import { needsPassphrase, unlockFirst } from "./unlocking";
import { dateTime, pickedTime } from "./format";
import { say, t } from "./i18n";
import { mailAccountsQuery, draftsQuery, outboxQuery } from "./queries";
import { Button } from "./ui/Button";
import { errorBox, errorText } from "./ui/classes";

export function Drafts() {
  const drafts = useQuery(draftsQuery);
  const accounts = useQuery(mailAccountsQuery);
  const goOn = useMutation({ mutationFn: compose, onError: (err, what) => void unlockFirst(err, () => goOn.mutate(what)) });
  if (drafts.isError) {
    return <p className={errorBox}>{t.outbox.draftsFailed({ reason: drafts.error.message })}</p>;
  }
  if (!drafts.data) {
    return null;
  }
  return (
    <div className="space-y-3">
      <p className="text-14 text-muted">
        {drafts.data.length === 0 ? t.outbox.noDrafts : t.outbox.draftsStored}
      </p>
      {goOn.isError && !needsPassphrase(goOn.error) && (
        <p role="alert" className={errorBox}>
          {goOn.error.message}
        </p>
      )}
      <ul className="space-y-2">
        {drafts.data.map((d) => (
          <li key={d.id || `m${d.messageId}`}>
            <button
              type="button"
              disabled={goOn.isPending}
              onClick={() => (d.messageId ? goOn.mutate({ mode: "continue", messageId: d.messageId }) : openDraft(d.id))}
              className="flex w-full items-baseline gap-3 rounded-control border border-line-strong bg-surface-raised p-3 text-left text-14 hover:bg-selected/50"
            >
              <span className="min-w-0 flex-1">
                <span className="block truncate font-medium">{d.subject || t.noSubject}</span>
                <span className="block truncate text-muted">{d.to || t.outbox.noRecipient}</span>
                {d.messageId && (
                  <span className="block truncate text-12 text-muted">
                    {t.outbox.elsewhere({ account: accounts.data?.find((a) => a.id === d.accountId)?.name ?? "" })}
                  </span>
                )}
                {d.notice && <span className="block text-12 text-warning">{t.compose.notices[d.notice]}</span>}
              </span>
              <time dateTime={d.updatedAt} className="shrink-0 text-12 text-muted">
                {dateTime(d.updatedAt)}
              </time>
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}

export function Outbox() {
  const outbox = useQuery(outboxQuery);
  if (outbox.isError) {
    return <p className={errorBox}>{t.outbox.failed({ reason: outbox.error.message })}</p>;
  }
  if (!outbox.data) {
    return null;
  }
  if (outbox.data.length === 0) {
    return <p className="text-14 text-muted">{t.outbox.empty}</p>;
  }
  return (
    <ul className="space-y-2">
      {outbox.data.map((item) => (
        <Item key={item.id} item={item} />
      ))}
    </ul>
  );
}

function describe(item: OutboxItem): string {
  switch (item.state) {
    case "sending":
      return t.outbox.sending;
    case "failed":
      return t.outbox.notSent;
    case "unclear":
      return t.outbox.unclear;
    case "sent":
      return t.outbox.noCopy;
    case "queued":
      if (item.error) {
        return t.outbox.nextTry({ time: dateTime(item.nextAttemptAt) });
      }
      return item.scheduledAt ? t.outbox.scheduled({ time: pickedTime(item.scheduledAt) }) : t.outbox.waiting;
  }
}

function Item({ item }: { item: OutboxItem }) {
  const queryClient = useQueryClient();
  const [confirming, setConfirming] = useState(false);
  const onSettled = () => {
    queryClient.invalidateQueries({ queryKey: outboxQuery.queryKey });
    queryClient.invalidateQueries({ queryKey: draftsQuery.queryKey });
  };
  const retry = useMutation({ mutationFn: () => api.retryOutbox(item.id), onSettled, onError: (err) => void unlockFirst(err, () => retry.mutate()) });
  const reschedule = useMutation({ mutationFn: (at: string) => api.rescheduleOutbox(item.id, { at }), onSettled, onError: (err, at) => void unlockFirst(err, () => reschedule.mutate(at)) });
  const discard = useMutation({ mutationFn: () => api.discardOutbox(item.id), onSettled });
  const edit = useMutation({
    mutationFn: () => api.editOutbox(item.id),
    onSuccess: ({ draftId }) => openDraft(draftId),
    onSettled,
  });
  const busy = item.state === "sending" || retry.isPending || reschedule.isPending || discard.isPending || edit.isPending;
  const error = [retry.error, reschedule.error].find((e) => e && !needsPassphrase(e)) ?? discard.error ?? edit.error;
  const attention = item.state === "failed" || item.state === "unclear";
  /** Nothing goes out, whatever the user does here. */
  const stays = isReadOnly(item, useQuery(mailAccountsQuery).data);

  return (
    <li className="space-y-2 rounded-control border border-line-strong bg-surface-raised p-3 text-14">
      <div className="flex items-baseline gap-3">
        <p className="min-w-0 flex-1 truncate font-medium">{item.subject || t.noSubject}</p>
        <time dateTime={item.createdAt} className="shrink-0 text-12 text-muted">
          {dateTime(item.createdAt)}
        </time>
      </div>
      <p className="truncate text-muted" title={item.to}>
        {t.outbox.to({ recipients: item.to })}
      </p>
      <p className={attention ? errorText : ""}>{describe(item)}</p>
      {item.blocked && <p className={`break-words ${errorText}`}>{say(item.blocked)}</p>}
      {item.error && <p className="break-words text-muted">{say(item.error)}</p>}
      {error && (
        <p role="alert" className={errorText}>
          {error.message}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        {!stays && (
          <Button disabled={busy} onClick={() => retry.mutate()}>
            {item.state === "unclear" ? t.outbox.sendAgain : item.state === "queued" && !item.error ? t.outbox.now : t.outbox.retry}
          </Button>
        )}
        {!stays && item.editable && item.state !== "unclear" && (
          <Button disabled={busy} onClick={() => showDialog({ kind: "sendLater", onPick: (at) => reschedule.mutate(at) })}>
            {item.scheduledAt ? t.outbox.otherTime : t.compose.later}
          </Button>
        )}
        {item.editable && (
          <Button disabled={busy} onClick={() => edit.mutate()}>{t.edit}</Button>
        )}
        {confirming ? (
          <>
            <Button disabled={busy} onClick={() => discard.mutate()}>
              {item.state === "sent" ? t.outbox.reallyNoCopy : t.reallyDiscard}
            </Button>
            <Button onClick={() => setConfirming(false)}>{t.keep}</Button>
          </>
        ) : (
          <Button disabled={busy} onClick={() => setConfirming(true)}>{t.discard}</Button>
        )}
      </div>
    </li>
  );
}
