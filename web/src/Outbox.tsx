import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { isReadOnly } from "./accounts.ts";
import { api, type OutboxItem } from "./api";
import { showDialog } from "./actions";
import { compose, openDraft } from "./drafts";
import { dateTime } from "./format";
import { sendTime } from "./SendLater";
import { say, t } from "./i18n";
import { accountsQuery, draftsQuery, outboxQuery } from "./queries";
import { errorBox, errorText, secondaryButton } from "./ui";

export function Drafts() {
  const drafts = useQuery(draftsQuery);
  const accounts = useQuery(accountsQuery);
  const goOn = useMutation({ mutationFn: compose });
  if (drafts.isError) {
    return <p className={errorBox}>{t.outbox.draftsFailed({ reason: drafts.error.message })}</p>;
  }
  if (!drafts.data) {
    return null;
  }
  return (
    <div className="space-y-3">
      <p className="text-sm text-zinc-500">
        {drafts.data.length === 0 ? t.outbox.noDrafts : t.outbox.draftsStored}
      </p>
      {goOn.isError && (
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
              className="flex w-full items-baseline gap-3 rounded-md border border-zinc-200 p-3 text-left text-sm hover:bg-zinc-50 dark:border-zinc-800 dark:hover:bg-zinc-900"
            >
              <span className="min-w-0 flex-1">
                <span className="block truncate font-medium">{d.subject || t.noSubject}</span>
                <span className="block truncate text-zinc-500">{d.to || t.outbox.noRecipient}</span>
                {d.messageId && (
                  <span className="block truncate text-xs text-zinc-500">
                    {t.outbox.elsewhere({ account: accounts.data?.find((a) => a.id === d.accountId)?.displayName ?? "" })}
                  </span>
                )}
                {d.notice && <span className="block text-xs text-amber-800 dark:text-amber-300">{t.compose.notices[d.notice]}</span>}
              </span>
              <time dateTime={d.updatedAt} className="shrink-0 text-xs text-zinc-500">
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
    return <p className="text-sm text-zinc-500">{t.outbox.empty}</p>;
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
      return item.scheduledAt ? t.outbox.scheduled({ time: sendTime(new Date(item.scheduledAt)) }) : t.outbox.waiting;
  }
}

function Item({ item }: { item: OutboxItem }) {
  const queryClient = useQueryClient();
  const [confirming, setConfirming] = useState(false);
  const onSettled = () => {
    queryClient.invalidateQueries({ queryKey: outboxQuery.queryKey });
    queryClient.invalidateQueries({ queryKey: draftsQuery.queryKey });
  };
  const retry = useMutation({ mutationFn: () => api.retryOutbox(item.id), onSettled });
  const reschedule = useMutation({ mutationFn: (at: string) => api.rescheduleOutbox(item.id, { at }), onSettled });
  const discard = useMutation({ mutationFn: () => api.discardOutbox(item.id), onSettled });
  const edit = useMutation({
    mutationFn: () => api.editOutbox(item.id),
    onSuccess: ({ draftId }) => openDraft(draftId),
    onSettled,
  });
  const busy = item.state === "sending" || retry.isPending || reschedule.isPending || discard.isPending || edit.isPending;
  const error = retry.error ?? reschedule.error ?? discard.error ?? edit.error;
  const attention = item.state === "failed" || item.state === "unclear";
  /** Nothing goes out, whatever the user does here. */
  const stays = isReadOnly(item, useQuery(accountsQuery).data);

  return (
    <li className="space-y-2 rounded-md border border-zinc-200 p-3 text-sm dark:border-zinc-800">
      <div className="flex items-baseline gap-3">
        <p className="min-w-0 flex-1 truncate font-medium">{item.subject || t.noSubject}</p>
        <time dateTime={item.createdAt} className="shrink-0 text-xs text-zinc-500">
          {dateTime(item.createdAt)}
        </time>
      </div>
      <p className="truncate text-zinc-500" title={item.to}>
        {t.outbox.to({ recipients: item.to })}
      </p>
      <p className={attention ? errorText : ""}>{describe(item)}</p>
      {item.blocked && <p className={`break-words ${errorText}`}>{say(item.blocked)}</p>}
      {item.error && <p className="break-words text-zinc-600 dark:text-zinc-400">{say(item.error)}</p>}
      {error && (
        <p role="alert" className={errorText}>
          {error.message}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        {!stays && (
          <button type="button" disabled={busy} onClick={() => retry.mutate()} className={secondaryButton}>
            {item.state === "unclear" ? t.outbox.sendAgain : item.state === "queued" && !item.error ? t.outbox.now : t.outbox.retry}
          </button>
        )}
        {!stays && item.editable && item.state !== "unclear" && (
          <button
            type="button"
            disabled={busy}
            onClick={() => showDialog({ kind: "sendLater", onPick: (at) => reschedule.mutate(at) })}
            className={secondaryButton}
          >
            {item.scheduledAt ? t.outbox.otherTime : t.compose.later}
          </button>
        )}
        {item.editable && (
          <button type="button" disabled={busy} onClick={() => edit.mutate()} className={secondaryButton}>
            {t.edit}
          </button>
        )}
        {confirming ? (
          <>
            <button type="button" disabled={busy} onClick={() => discard.mutate()} className={secondaryButton}>
              {item.state === "sent" ? t.outbox.reallyNoCopy : t.reallyDiscard}
            </button>
            <button type="button" onClick={() => setConfirming(false)} className={secondaryButton}>
              {t.keep}
            </button>
          </>
        ) : (
          <button type="button" disabled={busy} onClick={() => setConfirming(true)} className={secondaryButton}>
            {t.discard}
          </button>
        )}
      </div>
    </li>
  );
}
