import { useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { possibleSenders, senderLabel } from "./accounts.ts";
import { api, ApiError, type Draft, type DraftContent, type Upload } from "./api";
import { attachFile, closeDraft, forget, isUnsaved, loadDraft, openDraft, remember, rememberPlace, saveDraft, takeBack, takePlace } from "./drafts";
import { MenuButton } from "./Drawer";
import { fileSize } from "./format";
import { t } from "./i18n";
import { accountsQuery, draftsQuery, outboxQuery, statusQuery } from "./queries";
import Recipients from "./Recipients";
import { navigate } from "./router";
import RichEditor from "./RichEditor";
import type { Range } from "./richText.ts";
import { sendTime } from "./SendLater";
import { notify, showDialog } from "./actions";
import { exchangeInRich, exchangeSignature } from "./signature";
import { errorBox, errorText, field, primaryButton, secondaryButton, warningBox } from "./ui";

const saveDelay = 2000;

/** Writes a message. Remount it to switch to another draft. */
export default function Compose({ id }: { id: number }) {
  const query = useQuery({
    queryKey: ["draft", id],
    queryFn: () => loadDraft(id),
    staleTime: Infinity, // while it is open, only this page changes it
    gcTime: 0,
    retry: (count, err) => count < 2 && !(err instanceof ApiError && err.status === 404),
  });
  const newer = query.data && query.data.id !== id ? query.data.id : undefined;
  useEffect(() => {
    if (newer) {
      navigate(`/compose/${newer}`, { replace: true });
    }
  }, [newer]);
  if (query.isError) {
    return (
      <div className="space-y-3 p-6">
        <p className={errorBox}>{query.error.message}</p>
        <button type="button" onClick={closeDraft} className={secondaryButton}>
          {t.compose.back}
        </button>
      </div>
    );
  }
  return query.data && !newer ? <Editor draft={query.data} /> : null;
}

/** Stores the content a moment after the last change. After finish, leaving the page does nothing more. */
function useAutosave(id: number, content: DraftContent) {
  const queryClient = useQueryClient();
  const [state, setState] = useState<"saved" | "changed" | "failed">("saved");
  const first = useRef(content);
  const finished = useRef(false);

  useEffect(() => {
    if (content === first.current && !isUnsaved(id)) {
      return;
    }
    let current = true;
    let timer: number;
    remember(id, content);
    setState((old) => (old === "failed" ? old : "changed"));
    const attempt = () =>
      saveDraft(id).then(
        () => current && setState("saved"),
        () => {
          if (current) {
            setState("failed");
            timer = window.setTimeout(attempt, 2 * saveDelay);
          }
        },
      );
    timer = window.setTimeout(attempt, saveDelay);
    return () => {
      current = false;
      window.clearTimeout(timer);
    };
  }, [id, content]);

  useEffect(() => {
    finished.current = false;
    const flush = (leaving = false) =>
      void saveDraft(id)
        .then(() => (leaving && !finished.current ? api.closeDraft(id) : undefined))
        .then(() => queryClient.invalidateQueries({ queryKey: draftsQuery.queryKey }))
        .catch(() => {}); // it stays remembered
    // Switching to another app may be the last thing a phone lets us notice.
    const hidden = () => document.visibilityState === "hidden" && flush();
    const warn = (event: BeforeUnloadEvent) => {
      if (isUnsaved(id)) {
        flush();
        event.preventDefault();
      }
    };
    document.addEventListener("visibilitychange", hidden);
    window.addEventListener("beforeunload", warn);
    return () => {
      document.removeEventListener("visibilitychange", hidden);
      window.removeEventListener("beforeunload", warn);
      flush(true);
    };
  }, [id, queryClient]);

  return { state, finish: () => (finished.current = true) };
}

function Editor({ draft }: { draft: Draft }) {
  const queryClient = useQueryClient();
  const accounts = useQuery(accountsQuery);
  const status = useQuery(statusQuery);
  const [content, setContent] = useState<DraftContent>(() => {
    const { accountId, senderId, to, cc, bcc, subject, text, rich } = draft;
    return { accountId, senderId, to, cc, bcc, subject, text, rich };
  });
  const [showCopies, setShowCopies] = useState(draft.cc !== "" || draft.bcc !== "");
  const [files, setFiles] = useState<Upload[]>(draft.attachments);
  const [uploading, setUploading] = useState(0);
  const [uploadError, setUploadError] = useState("");
  const [confirming, setConfirming] = useState(false);
  const picker = useRef<HTMLInputElement>(null);
  const { state, finish } = useAutosave(draft.id, content);

  const change = (patch: Partial<DraftContent>) => setContent((old) => ({ ...old, ...patch }));

  const senders = possibleSenders(accounts.data, content.senderId);
  const sender = senders.find((s) => s.id === content.senderId);

  function sendFrom(id: number) {
    const next = senders.find((s) => s.id === id);
    if (next) {
      // Without the old address, its signature is unknown and stays.
      const { text, rich } = content;
      const signed = sender && {
        text: exchangeSignature(text, sender.signature, next.signature),
        rich: rich && exchangeInRich(rich, sender.signature, next.signature),
      };
      change({ accountId: next.accountId, senderId: id, ...signed });
    }
  }

  const format = useMutation({
    mutationFn: async () => {
      if (!content.rich) {
        change({ rich: (await api.convertText({ text: content.text })).rich });
        return;
      }
      const { text, plain } = await api.convertText({ rich: content.rich });
      const turnOff = () => change({ text, rich: null });
      if (plain) {
        turnOff();
      } else {
        showDialog({ kind: "confirm", title: t.editor.turnOffTitle, text: t.editor.turnOffText, button: t.editor.turnOff, run: turnOff });
      }
    },
  });

  // Another program may change it while it is open here.
  const drafts = useQuery(draftsQuery).data;
  const newer = drafts?.find((d) => d.replaces === draft.id);
  const notice = drafts?.find((d) => d.id === draft.id)?.notice ?? draft.notice;

  function done() {
    finish();
    forget(draft.id);
    queryClient.invalidateQueries({ queryKey: draftsQuery.queryKey });
    queryClient.invalidateQueries({ queryKey: outboxQuery.queryKey });
    closeDraft();
  }
  const send = useMutation({
    mutationFn: async (at?: string) => {
      await saveDraft(draft.id);
      return api.sendMessage({ draftId: draft.id, at });
    },
    onSuccess: ({ outboxId, undoSeconds }, at) => {
      const field = text.current;
      rememberPlace(draft.id, field ? { plain: [field.selectionStart, field.selectionEnd] } : { rich: richPlace.current });
      done();
      const undo = () => void takeBack(outboxId);
      if (at) {
        notify(t.compose.scheduled({ time: sendTime(new Date(at)) }), false, undo);
      } else if (undoSeconds > 0) {
        notify(t.compose.sent, false, undo, undefined, undoSeconds);
      }
    },
  });
  const sendLater = () => showDialog({ kind: "sendLater", onPick: (at) => send.mutate(at) });
  const discard = useMutation({ mutationFn: () => api.deleteDraft(draft.id), onSuccess: done });

  async function attach(list: FileList | null) {
    setUploadError("");
    const chosen = [...(list ?? [])];
    const limit = status.data?.maxUploadBytes ?? Infinity;
    const total = [...files, ...chosen].reduce((sum, f) => sum + f.size, 0);
    if (total > limit) {
      setUploadError(t.compose.tooLarge({ limit: fileSize(limit), total: fileSize(total) }));
      return;
    }
    setUploading((n) => n + chosen.length);
    for (const file of chosen) {
      try {
        const upload = await attachFile(draft.id, file);
        setFiles((old) => [...old, upload]);
      } catch (err) {
        setUploadError(`${file.name}: ${(err as Error).message}`);
      }
      setUploading((n) => n - 1);
    }
    queryClient.invalidateQueries({ queryKey: draftsQuery.queryKey });
  }

  async function detach(file: Upload) {
    setUploadError("");
    try {
      await api.deleteUpload(file.id);
      setFiles((old) => old.filter((f) => f.id !== file.id));
    } catch (err) {
      setUploadError((err as Error).message);
    }
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    send.mutate(undefined);
  }

  const busy = send.isPending || discard.isPending;
  const text = useRef<HTMLTextAreaElement>(null);
  const richPlace = useRef<Range>(undefined);
  const [place] = useState(() => takePlace(draft.id));
  const answering = useRef(draft.to !== "").current;
  useEffect(() => {
    if (place?.plain) { // taken back
      text.current?.focus();
      text.current?.setSelectionRange(...place.plain);
      return;
    }
    if (answering) {
      text.current?.focus();
    }
    // Above the signature and the quoted text.
    text.current?.setSelectionRange(0, 0);
    text.current?.scrollTo(0, 0);
  }, [answering, place]);

  return (
    <form
      onSubmit={submit}
      onKeyDown={(e) => {
        if (e.key === "Enter" && (e.ctrlKey || e.metaKey) && !busy && uploading === 0) {
          e.preventDefault();
          send.mutate(undefined);
        } else if (e.key === "Enter" && e.target instanceof HTMLInputElement) {
          e.preventDefault(); // too easy to hit for something that sends
        }
      }}
      onDragOver={(e) => e.preventDefault()}
      onDrop={(e) => {
        if (e.dataTransfer.files.length > 0) {
          e.preventDefault();
          void attach(e.dataTransfer.files);
        }
      }}
      className="flex min-h-0 flex-1 flex-col"
    >
      <header className="flex shrink-0 items-center gap-2 border-b border-zinc-200 px-4 text-sm max-md:flex-wrap max-md:py-2 md:h-14 md:px-6 dark:border-zinc-800">
        <MenuButton />
        <h1 className="min-w-0 flex-1 truncate font-semibold">{content.subject || t.compose.newMessage}</h1>
        <span role="status" className="text-xs text-zinc-500">
          {state === "changed" && t.saving}
          {state === "saved" && t.compose.saved}
          {state === "failed" && <span className={errorText}>{t.compose.notSaved}</span>}
        </span>
        <div className="contents max-md:flex max-md:w-full max-md:flex-wrap max-md:justify-end max-md:gap-2">
          <button type="button" onClick={closeDraft} disabled={busy} className={secondaryButton}>
            {t.close}
          </button>
          {confirming ? (
            <>
              <button type="button" onClick={() => discard.mutate()} disabled={busy} className={secondaryButton}>
                {t.reallyDiscard}
              </button>
              <button type="button" onClick={() => setConfirming(false)} disabled={busy} className={secondaryButton}>
                {t.keep}
              </button>
            </>
          ) : (
            <button type="button" onClick={() => setConfirming(true)} disabled={busy} className={secondaryButton}>
              {t.discard}
            </button>
          )}
          <button type="button" onClick={sendLater} disabled={busy || uploading > 0} className={secondaryButton}>
            {t.compose.later}
          </button>
          <button type="submit" disabled={busy || uploading > 0} className={primaryButton}>
            {send.isPending ? t.compose.sending : t.compose.send}
          </button>
        </div>
      </header>

      <div className="flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto px-4 py-4 md:px-6">
        {newer ? (
          <div role="status" className={`flex flex-wrap items-center gap-x-4 gap-y-2 ${warningBox}`}>
            <span className="min-w-60 flex-1">{t.compose.newerElsewhere}</span>
            <button type="button" onClick={() => openDraft(newer.id)} className="font-medium underline">
              {t.compose.showNewer}
            </button>
          </div>
        ) : (
          notice && (
            <p role="status" className={warningBox}>
              {t.compose.notices[notice]}
            </p>
          )
        )}
        {(send.error ?? discard.error ?? format.error) && (
          <p role="alert" className={errorBox}>
            {(send.error ?? discard.error ?? format.error)?.message}
          </p>
        )}
        <Line label={t.compose.from}>
          {sender && senders.length === 1 ? (
            <span className="min-w-0 py-2 text-base break-words md:text-sm">{senderLabel(sender)}</span>
          ) : (
            <select
              aria-label={t.compose.from}
              className={`${field} !mt-0`}
              value={content.senderId}
              onChange={(e) => sendFrom(Number(e.target.value))}
            >
              {!sender && <option value={content.senderId}>{accounts.data ? t.compose.chooseSender : ""}</option>}
              {senders.map((s) => (
                <option key={s.id} value={s.id}>
                  {senderLabel(s)}
                </option>
              ))}
            </select>
          )}
        </Line>
        <Line label={t.compose.to}>
          <Recipients label={t.compose.to} value={content.to} autoFocus={!answering && !place} onChange={(to) => change({ to })} />
          {!showCopies && (
            <button type="button" onClick={() => setShowCopies(true)} className="shrink-0 text-xs text-zinc-500 underline">
              {t.compose.copies}
            </button>
          )}
        </Line>
        {showCopies && (
          <>
            <Line label={t.compose.cc}>
              <Recipients label={t.compose.cc} value={content.cc} onChange={(cc) => change({ cc })} />
            </Line>
            <Line label={t.compose.bcc}>
              <Recipients label={t.compose.bcc} value={content.bcc} onChange={(bcc) => change({ bcc })} />
            </Line>
          </>
        )}
        <Line label={t.compose.subject}>
          <input
            aria-label={t.compose.subject}
            className={`${field} !mt-0`}
            value={content.subject}
            onChange={(e) => change({ subject: e.target.value })}
          />
        </Line>

        <div className="flex flex-wrap items-center gap-2 text-xs">
          <input
            ref={picker}
            type="file"
            multiple
            hidden
            onChange={(e) => {
              void attach(e.target.files);
              e.target.value = ""; // so that the same file can be chosen again
            }}
          />
          <button type="button" onClick={() => picker.current?.click()} className={`${secondaryButton} !py-1`}>
            {t.compose.attach}
          </button>
          <button
            type="button"
            aria-pressed={!!content.rich}
            disabled={format.isPending || busy}
            onClick={() => format.mutate()}
            className={`${secondaryButton} !py-1 ${content.rich ? "!border-brand bg-brand/15 dark:!border-sky-400 dark:bg-brand/50" : ""}`}
          >
            {t.editor.label}
          </button>
          {files.map((f) => (
            <span
              key={f.id}
              className="flex max-w-full items-baseline gap-2 rounded-md border border-zinc-300 px-2 py-1 dark:border-zinc-700"
            >
              <span className="truncate">{f.name}</span>
              <span className="shrink-0 text-zinc-500">{fileSize(f.size)}</span>
              <button type="button" aria-label={t.compose.remove({ name: f.name })} onClick={() => void detach(f)}>
                ×
              </button>
            </span>
          ))}
          {uploading > 0 && <span role="status">{t.compose.uploading}</span>}
        </div>
        {uploadError && (
          <p role="alert" className={errorBox}>
            {uploadError}
          </p>
        )}

        {content.rich ? (
          <RichEditor
            label={t.compose.text}
            value={content.rich}
            autoFocus={answering}
            place={place?.rich}
            onPlace={(range) => (richPlace.current = range)}
            onChange={(rich) => change({ rich })}
          />
        ) : (
          <textarea
            ref={text}
            aria-label={t.compose.text}
            className={`${field} min-h-60 flex-1 resize-none`}
            value={content.text}
            onChange={(e) => change({ text: e.target.value })}
          />
        )}
      </div>
    </form>
  );
}

function Line({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex items-center gap-3">
      <span aria-hidden className="w-14 shrink-0 text-sm text-zinc-500">
        {label}
      </span>
      {children}
    </div>
  );
}
