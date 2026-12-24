import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ApiError, type Address, type Draft, type DraftContent, type Upload } from "./api";
import { closeDraft, forget, formatAddress, isUnsaved, loadDraft, possibleSenders, remember, saveDraft, senderLabel } from "./drafts";
import { MenuButton } from "./Drawer";
import { fileSize } from "./format";
import { t } from "./i18n";
import { accountsQuery, draftsQuery, outboxQuery, statusQuery, suggestionsKey } from "./queries";
import { exchangeSignature } from "./signature";
import { errorBox, errorText, field, primaryButton, secondaryButton } from "./ui";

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
  return query.data ? <Editor draft={query.data} /> : null;
}

/** Stores the content a moment after the last change. */
function useAutosave(id: number, content: DraftContent) {
  const queryClient = useQueryClient();
  const [state, setState] = useState<"saved" | "changed" | "failed">("saved");
  const first = useRef(content);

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
    const flush = () =>
      void saveDraft(id)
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
      flush();
    };
  }, [id, queryClient]);

  return state;
}

function Editor({ draft }: { draft: Draft }) {
  const queryClient = useQueryClient();
  const accounts = useQuery(accountsQuery);
  const status = useQuery(statusQuery);
  const [content, setContent] = useState<DraftContent>(() => {
    const { accountId, senderId, to, cc, bcc, subject, text } = draft;
    return { accountId, senderId, to, cc, bcc, subject, text };
  });
  const [showCopies, setShowCopies] = useState(draft.cc !== "" || draft.bcc !== "");
  const [files, setFiles] = useState<Upload[]>(draft.attachments);
  const [uploading, setUploading] = useState(0);
  const [uploadError, setUploadError] = useState("");
  const [confirming, setConfirming] = useState(false);
  const picker = useRef<HTMLInputElement>(null);
  const state = useAutosave(draft.id, content);

  const change = (patch: Partial<DraftContent>) => setContent((old) => ({ ...old, ...patch }));

  const senders = possibleSenders(accounts.data, content.senderId);
  const sender = senders.find((s) => s.id === content.senderId);

  function sendFrom(id: number) {
    const next = senders.find((s) => s.id === id);
    if (next) {
      // Without the old address, its signature is unknown and stays.
      const text = sender ? exchangeSignature(content.text, sender.signature, next.signature) : content.text;
      change({ accountId: next.accountId, senderId: id, text });
    }
  }

  function done() {
    forget(draft.id);
    queryClient.invalidateQueries({ queryKey: draftsQuery.queryKey });
    queryClient.invalidateQueries({ queryKey: outboxQuery.queryKey });
    closeDraft();
  }
  const send = useMutation({
    mutationFn: async () => {
      await saveDraft(draft.id);
      await api.send(draft.id);
    },
    onSuccess: done,
  });
  const discard = useMutation({ mutationFn: () => api.deleteDraft(draft.id), onSuccess: done });

  async function attach(list: FileList | null) {
    setUploadError("");
    const chosen = [...(list ?? [])];
    const limit = status.data?.maxUploadBytes ?? Infinity;
    const total = [...files, ...chosen].reduce((sum, f) => sum + f.size, 0);
    if (total > limit) {
      setUploadError(t.compose.tooLarge(fileSize(limit), fileSize(total)));
      return;
    }
    setUploading((n) => n + chosen.length);
    for (const file of chosen) {
      try {
        const upload = await api.upload(draft.id, file);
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
    send.mutate();
  }

  const busy = send.isPending || discard.isPending;
  const text = useRef<HTMLTextAreaElement>(null);
  const answering = useRef(draft.to !== "").current;
  useEffect(() => {
    if (answering) {
      text.current?.focus();
    }
    // Above the signature and the quoted text.
    text.current?.setSelectionRange(0, 0);
    text.current?.scrollTo(0, 0);
  }, [answering]);

  return (
    <form
      onSubmit={submit}
      onKeyDown={(e) => {
        if (e.key === "Enter" && (e.ctrlKey || e.metaKey) && !busy && uploading === 0) {
          e.preventDefault();
          send.mutate();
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
          <button type="submit" disabled={busy || uploading > 0} className={primaryButton}>
            {send.isPending ? t.compose.sending : t.compose.send}
          </button>
        </div>
      </header>

      <div className="flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto px-4 py-4 md:px-6">
        {(send.error ?? discard.error) && (
          <p role="alert" className={errorBox}>
            {(send.error ?? discard.error)?.message}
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
          <Recipients label={t.compose.to} value={content.to} autoFocus={!answering} onChange={(to) => change({ to })} />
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
          {files.map((f) => (
            <span
              key={f.id}
              className="flex max-w-full items-baseline gap-2 rounded-md border border-zinc-300 px-2 py-1 dark:border-zinc-700"
            >
              <span className="truncate">{f.name}</span>
              <span className="shrink-0 text-zinc-500">{fileSize(f.size)}</span>
              <button type="button" aria-label={t.compose.remove(f.name)} onClick={() => void detach(f)}>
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

        <textarea
          ref={text}
          aria-label={t.compose.text}
          className={`${field} min-h-60 flex-1 resize-none`}
          value={content.text}
          onChange={(e) => change({ text: e.target.value })}
        />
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

/** Where the entry under the cursor starts: after the last comma outside quotes. */
function lastEntry(value: string): number {
  let start = 0;
  let quoted = false;
  for (let i = 0; i < value.length; i++) {
    if (value[i] === '"') {
      quoted = !quoted;
    } else if (!quoted && (value[i] === "," || value[i] === ";")) {
      start = i + 1;
    }
  }
  return start;
}

/** Addresses separated by commas, with suggestions for the last one. */
function Recipients({
  label,
  value,
  autoFocus,
  onChange,
}: {
  label: string;
  value: string;
  autoFocus?: boolean;
  onChange: (value: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(0); // -1: none
  const start = lastEntry(value);
  const typed = value.slice(start).trim();
  const query = useQuery({
    queryKey: [...suggestionsKey, typed],
    queryFn: () => api.suggestAddresses(typed),
    enabled: open && typed !== "",
    placeholderData: (previous) => previous,
    retry: false,
  });
  const list = open && typed !== "" ? (query.data ?? []) : [];
  const listId = `suggestions-${label}`;

  function choose(address: Address) {
    onChange(`${value.slice(0, start)}${start > 0 ? " " : ""}${formatAddress(address)}, `);
    setOpen(false);
  }

  function onKeyDown(e: KeyboardEvent) {
    if (list.length === 0 || e.ctrlKey || e.metaKey) {
      return;
    }
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      const next = e.key === "ArrowDown" ? active + 1 : Math.max(active, 0) + list.length - 1;
      setActive(next % list.length);
    } else if ((e.key === "Enter" || e.key === "Tab") && active >= 0) {
      choose(list[Math.min(active, list.length - 1)]);
    } else if (e.key === "Escape") {
      setOpen(false);
    } else {
      return;
    }
    e.preventDefault();
  }

  return (
    <div className="relative min-w-0 flex-1">
      <input
        className={`${field} !mt-0`}
        role="combobox"
        aria-label={label}
        aria-expanded={list.length > 0}
        aria-controls={listId}
        aria-activedescendant={list.length > 0 && active >= 0 ? `${listId}-${active}` : undefined}
        autoComplete="off"
        autoCapitalize="none"
        spellCheck={false}
        autoFocus={autoFocus}
        value={value}
        onChange={(e) => {
          onChange(e.target.value);
          setOpen(true);
          // Never replace what looks like a complete address by accident.
          setActive(/@[^@\s]+\.[^@\s]+$/.test(e.target.value) ? -1 : 0);
        }}
        onKeyDown={onKeyDown}
        onBlur={() => setOpen(false)}
      />
      {list.length > 0 && (
        <ul
          id={listId}
          role="listbox"
          className="absolute z-10 mt-1 w-full overflow-hidden rounded-md border border-zinc-300 bg-white text-sm shadow-lg dark:border-zinc-700 dark:bg-zinc-900"
        >
          {list.map((a, i) => (
            <li
              key={a.addr}
              id={`${listId}-${i}`}
              role="option"
              aria-selected={i === active}
              onMouseDown={(e) => {
                e.preventDefault(); // keeps the focus in the field
                choose(a);
              }}
              className={`cursor-pointer truncate px-3 py-1.5 ${i === active ? "bg-brand/10 dark:bg-brand/30" : ""}`}
            >
              {a.name && <span>{a.name} </span>}
              <span className="text-zinc-500">{a.addr}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
