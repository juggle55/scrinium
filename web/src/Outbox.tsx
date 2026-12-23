import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type OutboxItem } from "./api";
import { openDraft } from "./drafts";
import { draftsKey, outboxKey } from "./live";
import { errorBox, secondaryButton } from "./ui";

export function Drafts() {
  const drafts = useQuery({ queryKey: draftsKey, queryFn: api.drafts });
  if (drafts.isError) {
    return <p className={errorBox}>Can't load your drafts: {drafts.error.message}</p>;
  }
  if (!drafts.data) {
    return null;
  }
  return (
    <div className="space-y-3">
      <p className="text-sm text-zinc-500">
        {drafts.data.length === 0 ? "No drafts." : "These are stored in Scrinium only. Other mail programs do not see them."}
      </p>
      <ul className="space-y-2">
        {drafts.data.map((d) => (
          <li key={d.id}>
            <button
              type="button"
              onClick={() => openDraft(d.id)}
              className="flex w-full items-baseline gap-3 rounded-md border border-zinc-200 p-3 text-left text-sm hover:bg-zinc-50 dark:border-zinc-800 dark:hover:bg-zinc-900"
            >
              <span className="min-w-0 flex-1">
                <span className="block truncate font-medium">{d.subject || "(no subject)"}</span>
                <span className="block truncate text-zinc-500">{d.to || "(no recipient)"}</span>
              </span>
              <time dateTime={d.updatedAt} className="shrink-0 text-xs text-zinc-500">
                {time(d.updatedAt)}
              </time>
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}

export function Outbox() {
  const outbox = useQuery({ queryKey: outboxKey, queryFn: api.outbox });
  if (outbox.isError) {
    return <p className={errorBox}>Can't load the outbox: {outbox.error.message}</p>;
  }
  if (!outbox.data) {
    return null;
  }
  if (outbox.data.length === 0) {
    return <p className="text-sm text-zinc-500">Nothing is waiting to be sent.</p>;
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
      return "Sending…";
    case "failed":
      return "Not sent.";
    case "unclear":
      return "This may have been sent. Check with the recipient before you send it again, or they may get it twice.";
    case "sent":
      return "Sent, but the copy could not be stored in the Sent folder yet.";
    case "queued":
      return item.error ? `Not sent yet. Next try at ${time(item.nextAttemptAt)}.` : "Waiting to be sent.";
  }
}

function Item({ item }: { item: OutboxItem }) {
  const queryClient = useQueryClient();
  const [confirming, setConfirming] = useState(false);
  const onSettled = () => {
    queryClient.invalidateQueries({ queryKey: outboxKey });
    queryClient.invalidateQueries({ queryKey: draftsKey });
  };
  const retry = useMutation({ mutationFn: () => api.retryOutbox(item.id), onSettled });
  const discard = useMutation({ mutationFn: () => api.discardOutbox(item.id), onSettled });
  const edit = useMutation({
    mutationFn: () => api.editOutbox(item.id),
    onSuccess: ({ draftId }) => openDraft(draftId),
    onSettled,
  });
  const busy = item.state === "sending" || retry.isPending || discard.isPending || edit.isPending;
  const error = retry.error ?? discard.error ?? edit.error;
  const attention = item.state === "failed" || item.state === "unclear";

  return (
    <li className="space-y-2 rounded-md border border-zinc-200 p-3 text-sm dark:border-zinc-800">
      <div className="flex items-baseline gap-3">
        <p className="min-w-0 flex-1 truncate font-medium">{item.subject || "(no subject)"}</p>
        <time dateTime={item.createdAt} className="shrink-0 text-xs text-zinc-500">
          {time(item.createdAt)}
        </time>
      </div>
      <p className="truncate text-zinc-500" title={item.to}>
        To {item.to}
      </p>
      <p className={attention ? "text-red-700 dark:text-red-300" : ""}>{describe(item)}</p>
      {item.error && <p className="break-words text-zinc-600 dark:text-zinc-400">{item.error}</p>}
      {error && (
        <p role="alert" className="text-red-700 dark:text-red-300">
          {error.message}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <button type="button" disabled={busy} onClick={() => retry.mutate()} className={secondaryButton}>
          {item.state === "unclear" ? "Send again" : "Retry now"}
        </button>
        {item.state !== "sent" && (
          <button type="button" disabled={busy} onClick={() => edit.mutate()} className={secondaryButton}>
            Edit
          </button>
        )}
        {confirming ? (
          <>
            <button type="button" disabled={busy} onClick={() => discard.mutate()} className={secondaryButton}>
              {item.state === "sent" ? "Really give up the copy" : "Really discard"}
            </button>
            <button type="button" onClick={() => setConfirming(false)} className={secondaryButton}>
              Keep
            </button>
          </>
        ) : (
          <button type="button" disabled={busy} onClick={() => setConfirming(true)} className={secondaryButton}>
            Discard
          </button>
        )}
      </div>
    </li>
  );
}

function time(iso: string): string {
  return new Date(iso).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
}
